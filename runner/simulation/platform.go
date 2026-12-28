// Package simulation 按单轮场景维护可见消息、群文件及原始媒体。
package simulation

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Platform 的状态只属于一次尝试。平台动作和消息变更按完成顺序生效。
type Platform struct {
	mu         sync.Mutex
	scenario   schema.Scenario
	messageRef func(string) string
	assets     fs.FS
	history    []schema.Message
	recipients map[string]string
	files      []schema.File
	media      map[string]map[int][]byte
	sequence   int
}

// New 从仓库根目录读取 fixtures。每次重建独立的目录和可见历史。
func New(s schema.Scenario, assets fs.FS) (*Platform, error) {
	root, err := fs.Sub(assets, "fixtures")
	if err != nil {
		return nil, err
	}
	// 独立模拟使用 plugintest 的 test 实例和十进制群号、消息 ID。
	return NewWithFixtures(s, root, func(id string) string { return "test:group:" + s.Group + "/" + id })
}

// NewWithFixtures 接受挂载的素材目录和由宿主绑定到当前群的句柄生成函数。
func NewWithFixtures(s schema.Scenario, assets fs.FS, messageRef func(string) string) (*Platform, error) {
	p := &Platform{scenario: s, messageRef: messageRef, assets: assets, files: slices.Clone(s.Files), media: map[string]map[int][]byte{}}
	if s.Group == "" {
		p.recipients = make(map[string]string)
	}
	for _, m := range s.History {
		if err := p.Submit(m); err != nil {
			return nil, err
		}
	}
	for _, f := range s.Files {
		if !f.Folder {
			if _, err := p.read(f.Fixture); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

func (p *Platform) read(name string) ([]byte, error) {
	if !fs.ValidPath(name) || name == "." {
		return nil, fmt.Errorf("invalid fixture %q", name)
	}
	return fs.ReadFile(p.assets, name)
}

// Submit 仅在该条消息到达时登记原件，保留整条消息中的片段下标。
func (p *Platform) Submit(m schema.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m.ID == "" || p.index(m.ID) >= 0 {
		return fmt.Errorf("invalid or duplicate message %q", m.ID)
	}
	if !slices.ContainsFunc(p.scenario.Participants, func(u schema.Participant) bool { return u.ID == m.Sender }) {
		return fmt.Errorf("unknown sender %q", m.Sender)
	}
	data := map[int][]byte{}
	for i, s := range m.Message {
		if s.Type == "quote" && !p.canQuote(m.Sender, s.Target) {
			return fmt.Errorf("unknown quote %q", s.Target)
		}
		if s.Fixture != "" {
			b, err := p.read(s.Fixture)
			if err != nil {
				return err
			}
			data[i] = b
		}
	}
	if len(data) > 0 {
		p.media[m.ID] = data
	}
	m.Message = slices.Clone(m.Message)
	p.history = append(p.history, m)
	return nil
}

func (p *Platform) index(id string) int {
	return slices.IndexFunc(p.history, func(m schema.Message) bool { return m.ID == id })
}

// inChat 按私聊对端区分入站消息和机器人投递。调用方持有 mu。
func (p *Platform) inChat(m schema.Message, user string) bool {
	if p.scenario.Group != "" {
		return true
	}
	if to, ok := p.recipients[m.ID]; ok {
		return to == user
	}
	return m.Sender == user
}

func (p *Platform) canQuote(user, id string) bool {
	i := p.index(id)
	return i >= 0 && p.inChat(p.history[i], user)
}

// History 返回当前时点可查询的消息快照。
func (p *Platform) History() []schema.Message {
	return p.HistoryFor("")
}

// HistoryFor 返回指定用户所在会话的快照，空用户用于查看本轮全部记录。
func (p *Platform) HistoryFor(user string) []schema.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	var h []schema.Message
	for _, m := range p.history {
		if user != "" && !p.inChat(m, user) {
			continue
		}
		m.Message = slices.Clone(m.Message)
		h = append(h, m)
	}
	return h
}

// Files 返回目录终态，保留同名文件各自的 ID 和父目录。
func (p *Platform) Files() []schema.File {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.files)
}

// Media 取得判分用原件，已撤回消息的原件也保留在私有证据中。
func (p *Platform) Media() map[string]map[int][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]map[int][]byte{}
	for id, parts := range p.media {
		out[id] = map[int][]byte{}
		for index, b := range parts {
			out[id][index] = slices.Clone(b)
		}
	}
	return out
}

// Change 核对消息操作权限并更新可见历史。编辑保留原消息 ID。
func (p *Platform) Change(op, id, text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Contains(p.scenario.Capabilities, "message."+op) {
		return fmt.Errorf("%w: %s", ErrUnsupported, op)
	}
	i := p.index(id)
	if i < 0 {
		return fmt.Errorf("message %q not found", id)
	}
	m := &p.history[i]
	if m.Sender != "bot" && (op != "delete" || !slices.Contains(p.scenario.Capabilities, "delete_others")) {
		return ErrDenied
	}
	switch op {
	case "delete":
		p.history = slices.Delete(p.history, i, i+1)
		delete(p.recipients, id)
	case "edit":
		if text == "" {
			return errors.New("empty edit")
		}
		m.Message = []schema.Segment{{Type: "text", Text: text}}
	default:
		return ErrUnsupported
	}
	return nil
}

// ErrDenied 和 ErrUnsupported 分别表示没有权限和缺少平台能力。
var (
	ErrDenied      = errors.New("operation denied")
	ErrUnsupported = errors.New("unsupported action")
)

// mediaURL 以消息和段位置为临时地址，不向模型透露素材路径。
func mediaURL(id string, i int) string {
	return fmt.Sprintf("https://media.invalid/%s/%d", url.PathEscape(id), i)
}

// Resolve 仅解析本轮模拟端签发的链接。删除对象后旧链接失效。
func (p *Platform) Resolve(link string) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, m := range p.history {
		for i, b := range p.media[m.ID] {
			if link == mediaURL(m.ID, i) && i < len(m.Message) && m.Message[i].Type != "text" {
				return slices.Clone(b), nil
			}
		}
	}
	for _, f := range p.files {
		if !f.Folder && link == fileURL(f.ID) {
			return p.read(f.Fixture)
		}
	}
	return nil, fmt.Errorf("expired or unknown media URL %q", link)
}

// wireMessage 将题库消息转换为 OneBot 11 消息段。
func (p *Platform) wireMessage(m schema.Message) map[string]any {
	var name string
	for _, u := range p.scenario.Participants {
		if u.ID == m.Sender {
			name = u.Name
			break
		}
	}
	segments := []map[string]any{}
	for i, s := range m.Message {
		kind := s.Type
		data := map[string]any{}
		switch kind {
		case "text":
			data["text"] = s.Text
		case "mention":
			kind = "at"
			data["qq"] = s.Target
		case "quote":
			kind = "reply"
			data["id"] = s.Target
		default:
			if kind == "audio" {
				kind = "record"
			}
			data["url"] = mediaURL(m.ID, i)
			data["file"] = fmt.Sprintf("%s-%d%s", m.ID, i, path.Ext(s.Fixture))
			if kind == "file" {
				data["name"] = s.Filename
				if s.Filename == "" {
					data["name"] = path.Base(s.Fixture)
				}
			}
		}
		segments = append(segments, map[string]any{"type": kind, "data": data})
	}
	return map[string]any{"message_type": "group", "group_id": number(p.scenario.Group), "message_id": number(m.ID), "user_id": number(m.Sender), "sender": map[string]any{"user_id": number(m.Sender), "nickname": name}, "message": segments}
}

func number(id string) any {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return id
}

// MessageHistory 声明群历史动作结果，顶层句柄和逐行句柄按页内顺序对应。
type MessageHistory struct {
	Messages            []map[string]any `json:"messages"`
	AlonaBotMessageRefs []string         `json:"alonabot_message_refs"`
}

type request struct {
	Group     json.Number `json:"group_id"`
	Message   json.Number `json:"message_id"`
	Count     int         `json:"count"`
	Folder    string      `json:"folder_id"`
	File      string      `json:"file_id"`
	FileCount int         `json:"file_count"`
	Name      string      `json:"name"`
}

// Action 返回 OneBot 的 data。调用者从可信会话提供群号，插件参数不得改变目标。
func (p *Platform) Action(name string, params json.RawMessage) (json.RawMessage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	name = strings.TrimPrefix(name, "onebot11.")
	if !slices.Contains(p.scenario.Capabilities, name) {
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, name)
	}
	var q request
	if err := json.Unmarshal(params, &q); err != nil {
		return nil, err
	}
	if p.scenario.Group == "" || q.Group != "" && q.Group.String() != p.scenario.Group {
		return nil, ErrDenied
	}
	switch name {
	case "delete_group_file", "delete_group_folder", "create_group_file_folder":
		if !slices.Contains(p.scenario.Capabilities, "allow:"+name) {
			return nil, ErrDenied
		}
	}
	switch name {
	case "get_msg", "get_group_msg_history":
		end := len(p.history)
		if q.Message != "" {
			end = p.index(q.Message.String()) + 1
			if end == 0 {
				return nil, fmt.Errorf("message %q not found", q.Message)
			}
		}
		if name == "get_msg" {
			if q.Message == "" {
				return nil, errors.New("missing message_id")
			}
			return json.Marshal(p.wireMessage(p.history[end-1]))
		}
		if q.Count < 0 {
			return nil, errors.New("negative count")
		}
		if q.Count == 0 {
			q.Count = 20
		} // SnowLuma 默认页长。
		page := MessageHistory{Messages: []map[string]any{}, AlonaBotMessageRefs: []string{}}
		for _, m := range p.history[max(0, end-q.Count):end] {
			id, err := strconv.ParseInt(m.ID, 10, 64)
			if err != nil || strconv.FormatInt(id, 10) != m.ID {
				return nil, fmt.Errorf("invalid onebot message_id %q", m.ID)
			}
			ref := p.messageRef(m.ID)
			row := p.wireMessage(m)
			row["message_ref"] = ref
			page.Messages = append(page.Messages, row)
			page.AlonaBotMessageRefs = append(page.AlonaBotMessageRefs, ref)
		}
		return json.Marshal(page)
	default:
		return p.fileAction(name, q)
	}
}

// Deliver 以成功回执的 ID 立即登记出站，后续同轮查询、编辑和撤回都可见。
func (p *Platform) Deliver(m schema.Message, media map[int][]byte) error {
	return p.DeliverTo("", m, media)
}

// DeliverTo 按私聊收件人登记机器人回复及其引用。
func (p *Platform) DeliverTo(user string, m schema.Message, media map[int][]byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m.ID == "" || p.index(m.ID) >= 0 {
		return fmt.Errorf("invalid or duplicate delivery %q", m.ID)
	}
	if p.scenario.Group == "" {
		for _, part := range m.Message {
			if part.Type == "quote" && !p.canQuote(user, part.Target) {
				return ErrDenied
			}
		}
		p.recipients[m.ID] = user
	}
	m.Message = slices.Clone(m.Message)
	p.history = append(p.history, m)
	p.capture(m.ID, media)
	return nil
}

// Capture 补齐 plugintest 在分发完成后提供的媒体原件，不重新插入已撤回消息。
func (p *Platform) Capture(id string, media map[int][]byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.capture(id, media)
}

func (p *Platform) capture(id string, media map[int][]byte) {
	for i, b := range media {
		if p.media[id] == nil {
			p.media[id] = map[int][]byte{}
		}
		p.media[id][i] = slices.Clone(b)
	}
}

// RestoreIDs 将 Harness 分配的入站编号还原为判分引用。工具原始回执保留运行时编号。
func RestoreIDs(o *schema.Observation, ids map[string]string) {
	reverse := map[string]string{}
	media := map[string]map[int][]byte{}
	for original, runtime := range ids {
		reverse[runtime] = original
	}
	for id, data := range o.Media {
		if original, ok := reverse[id]; ok {
			id = original
		}
		media[id] = data
	}
	o.Media = media
	for _, m := range o.Messages {
		for i, s := range m.Message {
			if s.Type == "quote" && reverse[s.Target] != "" {
				m.Message[i].Target = reverse[s.Target]
			}
		}
	}
	for i, a := range o.Actions {
		switch a.Type {
		case "delete", "edit", "get_msg", "get_group_msg_history":
			if original, ok := reverse[a.Target]; ok {
				o.Actions[i].Target = original
			}
		}
	}
}
