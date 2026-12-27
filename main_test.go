package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"noteapp/config"
	"noteapp/models"
	"noteapp/routers"
)

func TestMain(m *testing.M) {
	// 先把配置相关的环境变量固定住，config.Load 只读一次
	os.Setenv("NOTE_JWT_SECRET", "unit-test-secret")
	os.Setenv("NOTE_MODE", "test")
	os.Exit(m.Run())
}

// setup 每个测试用独立的临时 SQLite 文件，互不干扰。
func setup(t *testing.T) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)

	cfg := *config.Load()
	cfg.DBPath = filepath.Join(t.TempDir(), "note_test.db")
	conn, err := models.InitDB(&cfg)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	if err := models.AutoMigrate(conn); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	t.Cleanup(func() { models.Close(conn) })
	return routers.Setup(&cfg)
}

type apiResult struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type loginData struct {
	Token string `json:"token"`
	User  struct {
		ID       uint   `json:"id"`
		Username string `json:"username"`
		Nickname string `json:"nickname"`
	} `json:"user"`
}

type noteDTO struct {
	ID      uint     `json:"id"`
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Summary string   `json:"summary"`
	Pinned  int      `json:"pinned"`
	Tags    []string `json:"tags"`
}

type pageData struct {
	Total int64     `json:"total"`
	Page  int       `json:"page"`
	Size  int       `json:"size"`
	List  []noteDTO `json:"list"`
}

type overviewData struct {
	NoteTotal int64 `json:"note_total"`
	TagTotal  int64 `json:"tag_total"`
	PinnedNum int64 `json:"pinned_num"`
}

type tagStat struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	NoteCount int64  `json:"note_count"`
}

// call 发请求并解析统一返回结构。body 传 string 时原样发送，其余按 JSON 序列化。
func call(t *testing.T, h http.Handler, method, path, token string, body any) (int, apiResult) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		switch v := body.(type) {
		case string:
			reader = strings.NewReader(v)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("序列化请求体失败: %v", err)
			}
			reader = bytes.NewReader(b)
		}
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	var res apiResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("%s %s 返回的不是合法 JSON: %s", method, path, w.Body.String())
	}
	return w.Code, res
}

func decodeData[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("解析 data 失败: %v，原始内容: %s", err, raw)
	}
	return v
}

func registerAndLogin(t *testing.T, h http.Handler, username, password string) string {
	t.Helper()
	_, reg := call(t, h, "POST", "/api/v1/user/register", "", map[string]string{
		"username": username, "password": password, "nickname": username,
	})
	if reg.Code != 0 {
		t.Fatalf("注册 %s 失败: %+v", username, reg)
	}
	_, login := call(t, h, "POST", "/api/v1/user/login", "", map[string]string{
		"username": username, "password": password,
	})
	if login.Code != 0 {
		t.Fatalf("登录 %s 失败: %+v", username, login)
	}
	return decodeData[loginData](t, login.Data).Token
}

func TestPing(t *testing.T) {
	h := setup(t)
	status, res := call(t, h, "GET", "/api/v1/ping", "", nil)
	if status != http.StatusOK || res.Code != 0 {
		t.Fatalf("ping 应该成功，status=%d code=%d", status, res.Code)
	}
	data := decodeData[map[string]string](t, res.Data)
	if data["status"] != "running" {
		t.Fatalf("status 字段不对: %v", data)
	}
}

func TestRegisterAndLogin(t *testing.T) {
	h := setup(t)

	_, res := call(t, h, "POST", "/api/v1/user/register", "", map[string]string{
		"username": "demo", "password": "demo1234", "nickname": "小明",
	})
	if res.Code != 0 {
		t.Fatalf("注册应该成功: %+v", res)
	}
	// 用户名不区分大小写，重复注册要拦住
	_, dup := call(t, h, "POST", "/api/v1/user/register", "", map[string]string{
		"username": "DEMO", "password": "demo1234",
	})
	if dup.Code != 1002 {
		t.Fatalf("重复用户名应返回 1002，得到 %d", dup.Code)
	}
	// 非法用户名、太短的密码
	if _, r := call(t, h, "POST", "/api/v1/user/register", "", map[string]string{"username": "ab", "password": "demo1234"}); r.Code != 1001 {
		t.Fatalf("非法用户名应返回 1001，得到 %d", r.Code)
	}
	if _, r := call(t, h, "POST", "/api/v1/user/register", "", map[string]string{"username": "okname", "password": "123"}); r.Code != 1001 {
		t.Fatalf("短密码应返回 1001，得到 %d", r.Code)
	}

	// 登录失败的各种情况
	if _, r := call(t, h, "POST", "/api/v1/user/login", "", map[string]string{"username": "demo", "password": "wrongpass"}); r.Code != 1004 {
		t.Fatalf("密码错误应返回 1004，得到 %d", r.Code)
	}
	if _, r := call(t, h, "POST", "/api/v1/user/login", "", map[string]string{"username": "nobody", "password": "demo1234"}); r.Code != 1003 {
		t.Fatalf("用户不存在应返回 1003，得到 %d", r.Code)
	}

	_, login := call(t, h, "POST", "/api/v1/user/login", "", map[string]string{"username": "demo", "password": "demo1234"})
	if login.Code != 0 {
		t.Fatalf("登录应该成功: %+v", login)
	}
	ld := decodeData[loginData](t, login.Data)
	if ld.Token == "" || ld.User.Username != "demo" || ld.User.Nickname != "小明" {
		t.Fatalf("登录返回不对: %+v", ld)
	}

	// 没带令牌、带假令牌都该 401
	if status, r := call(t, h, "GET", "/api/v1/user/profile", "", nil); status != http.StatusUnauthorized || r.Code != 1005 {
		t.Fatalf("无令牌应 401/1005，得到 %d/%d", status, r.Code)
	}
	if status, r := call(t, h, "GET", "/api/v1/user/profile", "not-a-real-token", nil); status != http.StatusUnauthorized || r.Code != 1005 {
		t.Fatalf("假令牌应 401/1005，得到 %d/%d", status, r.Code)
	}

	status, prof := call(t, h, "GET", "/api/v1/user/profile", ld.Token, nil)
	if status != http.StatusOK || prof.Code != 0 {
		t.Fatalf("拿令牌查资料失败: %d %+v", status, prof)
	}
	pd := decodeData[struct {
		Username string       `json:"username"`
		Nickname string       `json:"nickname"`
		Overview overviewData `json:"overview"`
	}](t, prof.Data)
	if pd.Username != "demo" || pd.Nickname != "小明" || pd.Overview.NoteTotal != 0 {
		t.Fatalf("个人资料不对: %+v", pd)
	}
}

func TestNotesLifecycle(t *testing.T) {
	h := setup(t)
	token := registerAndLogin(t, h, "alice", "alice123")

	// 建两条笔记，第一条置顶带两个标签
	_, c1 := call(t, h, "POST", "/api/v1/notes", token, map[string]any{
		"title": "Go 学习笔记", "content": "今天学了 goroutine 和 channel", "tags": []string{"golang", "学习"}, "pinned": 1,
	})
	if c1.Code != 0 {
		t.Fatalf("创建笔记失败: %+v", c1)
	}
	n1 := decodeData[noteDTO](t, c1.Data)
	if n1.ID == 0 || len(n1.Tags) != 2 || n1.Pinned != 1 || n1.Content == "" {
		t.Fatalf("新建返回不对: %+v", n1)
	}
	_, c2 := call(t, h, "POST", "/api/v1/notes", token, map[string]any{
		"title": "购物清单", "content": "牛奶 鸡蛋", "tags": []string{"生活"},
	})
	if c2.Code != 0 {
		t.Fatalf("创建第二条失败: %+v", c2)
	}
	n2 := decodeData[noteDTO](t, c2.Data)

	// 校验：空标题、标签超过 10 个
	if _, r := call(t, h, "POST", "/api/v1/notes", token, map[string]any{"title": "  "}); r.Code != 1001 {
		t.Fatalf("空标题应返回 1001，得到 %d", r.Code)
	}
	tooMany := make([]string, 0, 11)
	for i := 0; i < 11; i++ {
		tooMany = append(tooMany, "tag"+string(rune('a'+i)))
	}
	if _, r := call(t, h, "POST", "/api/v1/notes", token, map[string]any{"title": "标签太多", "tags": tooMany}); r.Code != 1001 {
		t.Fatalf("标签超过 10 个应返回 1001，得到 %d", r.Code)
	}

	// 列表：置顶的排前面，列表里只给摘要不给全文
	_, listRes := call(t, h, "GET", "/api/v1/notes", token, nil)
	page := decodeData[pageData](t, listRes.Data)
	if page.Total != 2 || len(page.List) != 2 {
		t.Fatalf("列表应有 2 条: %+v", page)
	}
	if page.List[0].ID != n1.ID || page.List[0].Pinned != 1 {
		t.Fatalf("置顶笔记应排第一: %+v", page.List[0])
	}
	if page.List[0].Content != "" || page.List[0].Summary == "" {
		t.Fatalf("列表应返回摘要而不是全文: %+v", page.List[0])
	}

	// 分页 size=1 第二页拿到另一条
	_, p2 := call(t, h, "GET", "/api/v1/notes?page=2&size=1", token, nil)
	page2 := decodeData[pageData](t, p2.Data)
	if page2.Total != 2 || len(page2.List) != 1 || page2.List[0].ID != n2.ID {
		t.Fatalf("第二页内容不对: %+v", page2)
	}

	// 详情带全文
	_, detail := call(t, h, "GET", "/api/v1/notes/"+itoa(n1.ID), token, nil)
	d := decodeData[noteDTO](t, detail.Data)
	if d.Content != "今天学了 goroutine 和 channel" || len(d.Tags) != 2 {
		t.Fatalf("详情不对: %+v", d)
	}

	// 更新：标题去首尾空格、标签换成只剩 golang、取消置顶
	_, upd := call(t, h, "PUT", "/api/v1/notes/"+itoa(n1.ID), token, map[string]any{
		"title": "  Go 并发笔记  ", "tags": []string{"golang"}, "pinned": 0,
	})
	if upd.Code != 0 {
		t.Fatalf("更新失败: %+v", upd)
	}
	u := decodeData[noteDTO](t, upd.Data)
	if u.Title != "Go 并发笔记" || u.Pinned != 0 || len(u.Tags) != 1 || u.Tags[0] != "golang" {
		t.Fatalf("更新结果不对: %+v", u)
	}
	// 只改标题时其它字段不动
	_, upd2 := call(t, h, "PUT", "/api/v1/notes/"+itoa(n1.ID), token, map[string]any{"pinned": 1})
	if upd2.Code != 0 || decodeData[noteDTO](t, upd2.Data).Title != "Go 并发笔记" {
		t.Fatalf("只更新 pinned 不应改标题: %+v", upd2)
	}

	// 搜索：正文命中、LIKE 通配符被转义（搜 % 不应把全部捞出来）、空关键词报错
	_, s := call(t, h, "GET", "/api/v1/notes/search?keyword=goroutine", token, nil)
	sd := decodeData[struct {
		Keyword string   `json:"keyword"`
		Page    pageData `json:"page"`
	}](t, s.Data)
	if sd.Page.Total != 1 || sd.Page.List[0].ID != n1.ID {
		t.Fatalf("搜索 goroutine 应只命中第一条: %+v", sd)
	}
	_, sWild := call(t, h, "GET", "/api/v1/notes/search?keyword=%25", token, nil)
	if sw := decodeData[struct {
		Page pageData `json:"page"`
	}](t, sWild.Data); sw.Page.Total != 0 {
		t.Fatalf("搜 %% 应该 0 条（通配符要转义），得到 %d", sw.Page.Total)
	}
	if _, r := call(t, h, "GET", "/api/v1/notes/search?keyword=", token, nil); r.Code != 1001 {
		t.Fatalf("空关键词应返回 1001，得到 %d", r.Code)
	}

	// 标签：列表带笔记数，按标签查笔记，孤儿标签已被清理
	_, tagsRes := call(t, h, "GET", "/api/v1/tags", token, nil)
	tags := decodeData[struct {
		Total int       `json:"total"`
		List  []tagStat `json:"list"`
	}](t, tagsRes.Data)
	if tags.Total != 2 {
		t.Fatalf("更新后应剩 golang 和 生活 两个标签（学过的孤儿标签要清掉），得到 %+v", tags.List)
	}
	_, byTag := call(t, h, "GET", "/api/v1/tags/notes?name=golang", token, nil)
	bt := decodeData[struct {
		Tag  string   `json:"tag"`
		Page pageData `json:"page"`
	}](t, byTag.Data)
	if bt.Page.Total != 1 || bt.Page.List[0].ID != n1.ID {
		t.Fatalf("按标签查笔记不对: %+v", bt)
	}
	if _, r := call(t, h, "GET", "/api/v1/tags/notes?name=不存在", token, nil); r.Code != 1007 {
		t.Fatalf("查不存在的标签应返回 1007，得到 %d", r.Code)
	}

	// 统计概览
	_, ovRes := call(t, h, "GET", "/api/v1/notes/overview", token, nil)
	ov := decodeData[overviewData](t, ovRes.Data)
	if ov.NoteTotal != 2 || ov.PinnedNum != 1 || ov.TagTotal != 2 {
		t.Fatalf("概览数据不对: %+v", ov)
	}

	// 删笔记：详情查不到，golang 没有笔记引用了也应该被清掉
	if _, r := call(t, h, "DELETE", "/api/v1/notes/"+itoa(n1.ID), token, nil); r.Code != 0 {
		t.Fatalf("删除失败: %+v", r)
	}
	if _, r := call(t, h, "GET", "/api/v1/notes/"+itoa(n1.ID), token, nil); r.Code != 1007 {
		t.Fatalf("删掉后应返回 1007，得到 %d", r.Code)
	}
	if _, r := call(t, h, "GET", "/api/v1/tags/notes?name=golang", token, nil); r.Code != 1007 {
		t.Fatalf("golang 标签应已清理，得到 %d", r.Code)
	}

	// 单独建标签 / 删标签
	_, ct := call(t, h, "POST", "/api/v1/tags", token, map[string]string{"name": "工作"})
	if ct.Code != 0 {
		t.Fatalf("建标签失败: %+v", ct)
	}
	tag := decodeData[tagStat](t, ct.Data)
	if _, r := call(t, h, "DELETE", "/api/v1/tags/"+itoa(tag.ID), token, nil); r.Code != 0 {
		t.Fatalf("删标签失败: %+v", r)
	}
	if _, r := call(t, h, "DELETE", "/api/v1/tags/"+itoa(tag.ID), token, nil); r.Code != 1007 {
		t.Fatalf("重复删标签应返回 1007，得到 %d", r.Code)
	}
}

func TestUserDataIsolation(t *testing.T) {
	h := setup(t)
	alice := registerAndLogin(t, h, "alice", "alice123")
	bob := registerAndLogin(t, h, "bob", "bob12345")

	_, c := call(t, h, "POST", "/api/v1/notes", alice, map[string]any{"title": "秘密笔记", "content": "只给 alice 看"})
	if c.Code != 0 {
		t.Fatalf("创建失败: %+v", c)
	}
	note := decodeData[noteDTO](t, c.Data)

	// bob 读、改、删 alice 的笔记，一律当不存在
	if _, r := call(t, h, "GET", "/api/v1/notes/"+itoa(note.ID), bob, nil); r.Code != 1007 {
		t.Fatalf("越权读应返回 1007，得到 %d", r.Code)
	}
	if _, r := call(t, h, "PUT", "/api/v1/notes/"+itoa(note.ID), bob, map[string]any{"title": "被改了"}); r.Code != 1007 {
		t.Fatalf("越权改应返回 1007，得到 %d", r.Code)
	}
	if _, r := call(t, h, "DELETE", "/api/v1/notes/"+itoa(note.ID), bob, nil); r.Code != 1007 {
		t.Fatalf("越权删应返回 1007，得到 %d", r.Code)
	}
	// bob 的列表和搜索里看不到 alice 的笔记
	_, list := call(t, h, "GET", "/api/v1/notes", bob, nil)
	if p := decodeData[pageData](t, list.Data); p.Total != 0 {
		t.Fatalf("bob 的列表应只有 0 条，得到 %d", p.Total)
	}
	_, search := call(t, h, "GET", "/api/v1/notes/search?keyword=alice", bob, nil)
	if s := decodeData[struct {
		Page pageData `json:"page"`
	}](t, search.Data); s.Page.Total != 0 {
		t.Fatalf("bob 不该搜到 alice 的笔记，得到 %d", s.Page.Total)
	}
	// alice 自己还能正常看到
	_, own := call(t, h, "GET", "/api/v1/notes/"+itoa(note.ID), alice, nil)
	if own.Code != 0 || decodeData[noteDTO](t, own.Data).Title != "秘密笔记" {
		t.Fatalf("alice 读自己的笔记失败: %+v", own)
	}
}

func TestProfileNicknameAndPassword(t *testing.T) {
	h := setup(t)
	token := registerAndLogin(t, h, "carol", "carol123")

	_, nk := call(t, h, "PUT", "/api/v1/user/nickname", token, map[string]string{"nickname": "  新名字  "})
	if nk.Code != 0 {
		t.Fatalf("改昵称失败: %+v", nk)
	}
	_, prof := call(t, h, "GET", "/api/v1/user/profile", token, nil)
	p := decodeData[struct {
		Nickname string `json:"nickname"`
	}](t, prof.Data)
	if p.Nickname != "新名字" {
		t.Fatalf("昵称应去掉首尾空格，得到 %q", p.Nickname)
	}
	if _, r := call(t, h, "PUT", "/api/v1/user/nickname", token, map[string]string{"nickname": "   "}); r.Code != 1001 {
		t.Fatalf("空昵称应返回 1001，得到 %d", r.Code)
	}

	// 改密码：旧密码错、新旧相同、正常修改
	if _, r := call(t, h, "PUT", "/api/v1/user/password", token, map[string]string{"old_password": "wrong123", "new_password": "newpass123"}); r.Code != 1004 {
		t.Fatalf("旧密码错应返回 1004，得到 %d", r.Code)
	}
	if _, r := call(t, h, "PUT", "/api/v1/user/password", token, map[string]string{"old_password": "carol123", "new_password": "carol123"}); r.Code != 1001 {
		t.Fatalf("新旧相同应返回 1001，得到 %d", r.Code)
	}
	if _, r := call(t, h, "PUT", "/api/v1/user/password", token, map[string]string{"old_password": "carol123", "new_password": "newpass123"}); r.Code != 0 {
		t.Fatalf("改密码失败: %+v", r)
	}
	if _, r := call(t, h, "POST", "/api/v1/user/login", "", map[string]string{"username": "carol", "password": "carol123"}); r.Code != 1004 {
		t.Fatalf("旧密码应登录失败，得到 %d", r.Code)
	}
	if _, r := call(t, h, "POST", "/api/v1/user/login", "", map[string]string{"username": "carol", "password": "newpass123"}); r.Code != 0 {
		t.Fatalf("新密码应登录成功: %+v", r)
	}
}

func TestBodyLimitAndNotFound(t *testing.T) {
	h := setup(t)

	// 超过 2MB 的请求体直接拒掉
	big := `{"username":"` + strings.Repeat("a", 3<<20) + `","password":"x"}`
	_, r := call(t, h, "POST", "/api/v1/user/login", "", big)
	if r.Code != 1001 || !strings.Contains(r.Msg, "过大") {
		t.Fatalf("超大请求体应被拦截，得到 %+v", r)
	}

	status, res := call(t, h, "GET", "/api/v1/not-exist", "", nil)
	if status != http.StatusNotFound || res.Code != 1007 {
		t.Fatalf("不存在的路由应 404/1007，得到 %d/%d", status, res.Code)
	}
}

func itoa(v uint) string {
	return strconv.FormatUint(uint64(v), 10)
}
