package command

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
)

var messageKinds = filterOptions{{Input: "person", APICode: "person", Label: "联系人"}, {Input: "group", APICode: "group", Label: "群组"}}
var messageStates = EnumSpec{
	{Code: "attachment_ready", Label: "已核对本地附件"},
	{Code: "invalid_attachment", Label: "附件无效，请检查本地文件是否存在、可读且为普通文件"},
	{Code: "attachment_changed", Label: "附件已变更或不可读，请重新选择并确认，未发送"},
	{Code: "ready", Label: "已登录"}, {Code: "success", Label: "搜索完成"}, {Code: "selected", Label: "已选择"}, {Code: "sent", Label: "发送成功"},
	{Code: "not_installed", Label: "未找到通信工具，请检查 PATH 或运行 ml message install"},
	{Code: "invalid_cli", Label: "无法识别通信工具，请检查安装来源和版本"},
	{Code: "install_success", Label: "已安装并验证"}, {Code: "already_installed", Label: "已安装"},
	{Code: "install_failed", Label: "安装失败，请检查 Windows、Node.js、npm、安装源及 PATH"},
	{Code: "login_success", Label: "登录成功"}, {Code: "login_cancelled", Label: "窗口已关闭，未完成登录"},
	{Code: "login_unavailable", Label: "请在本机 CMD 运行配置的通信工具登录命令"},
	{Code: "login_timeout", Label: "登录超时"}, {Code: "auth_unknown", Label: "无法核实登录身份，请检查 ml message status"},
	{Code: "refresh_pending", Label: "等待自动刷新"}, {Code: "not_authenticated", Label: "请运行 ml message login"},
	{Code: "not_found", Label: "未找到匹配对象，请修改关键词"}, {Code: "selection_required", Label: "请核对候选并明确选择"},
	{Code: "confirmation_required", Label: "需要用户确认"}, {Code: "cancelled", Label: "已取消或交互超时"},
	{Code: "execution_error", Label: "工具执行异常，未发送"},
	{Code: "not_configured", Label: "请在分发配置中设置 message.name、message.cli 和有效的账号字段"},
	{Code: "tool_mismatch", Label: "通信工具与当前配置不一致，请核对后重新发起"},
	{Code: "search_failed", Label: "通信工具搜索失败，请核对登录状态或重试"},
	{Code: "search_timeout", Label: "搜索超时，请重试"},
	{Code: "verification_failed", Label: "搜索结果验证失败，请检查验证状态"},
	{Code: "invalid_response", Label: "搜索结果格式异常，请检查输出是否为完整 JSON"},
	{Code: "missing_field", Label: "缺少有效账号或群号，请检查 message.account_field 或 groupId"},
	{Code: "send_failed", Label: "发送被拒绝"}, {Code: "send_unknown", Label: "无法确定发送结果，请在通信工具核对，切勿自动重发"},
}

type msgContact struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Dept  string `json:"department,omitempty"`
	Owner string `json:"owner,omitempty"`
}

func (c msgContact) cells(kind string) []string {
	if kind == "group" {
		return []string{c.ID, c.Name, c.Owner}
	}
	return []string{c.Name, c.ID, c.Dept}
}

type msgResult struct {
	ToolStamp        string            `json:"tool_stamp,omitempty"`
	AttachmentKey    string            `json:"attachment_key,omitempty"`
	AttachmentName   string            `json:"attachment_name,omitempty"`
	Tool             string            `json:"tool_name,omitempty"`
	ConfigID         string            `json:"config_id,omitempty"`
	Package          string            `json:"package,omitempty"`
	InstallVersion   string            `json:"install_version,omitempty"`
	CLI              string            `json:"cli,omitempty"`
	More             bool              `json:"more_results,omitempty"`
	Expires          int64             `json:"expires_in_seconds,omitempty"`
	MessageType      string            `json:"message_type,omitempty"`
	Status           string            `json:"status"`
	Message          string            `json:"message,omitempty"`
	Version          string            `json:"version,omitempty"`
	UID              string            `json:"uid,omitempty"`
	Environment      string            `json:"environment,omitempty"`
	InstallAvailable bool              `json:"install_available,omitempty"`
	InstallURL       string            `json:"install_url,omitempty"`
	Registry         string            `json:"registry,omitempty"`
	Insecure         bool              `json:"insecure,omitempty"`
	Kind             string            `json:"type,omitempty"`
	Items            []msgContact      `json:"items,omitempty"`
	Selected         *msgContact       `json:"selected,omitempty"`
	Target           string            `json:"target,omitempty"`
	TargetType       string            `json:"target_type,omitempty"`
	IDs              []string          `json:"message_ids,omitempty"`
	Time             string            `json:"send_time,omitempty"`
	Code             string            `json:"result_code,omitempty"`
	Fields           map[string]string `json:"fields,omitempty"`
}
type msgInput struct {
	attachment                                           messageAttachment
	action, kind, keyword, text, target, at, uid         string
	choose, all, confirm, yes, upgrade, reinstall, stdin bool
}

func newMessage(paths func() (localstate.Paths, error)) *cobra.Command {
	root := &cobra.Command{Use: "message", Short: "管理通信工具登录、联系人和消息"}
	search := &cobra.Command{Use: "search", Short: "搜索通信工具联系人和群组"}
	send := &cobra.Command{Use: "send", Short: "发送文本、图片或文件"}
	root.AddCommand(search, send)
	leaf := func(parent *cobra.Command, use, short, example string, n int) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: short, Example: example, Args: positional(n)}
		outputFlag(cmd)
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			in, err := parseMessage(cmd, args)
			if err != nil {
				return usageError{err}
			}
			p, err := paths()
			if err != nil {
				return err
			}
			r := runMessage(cmd, in, p.MessageSettings())
			return r.write(cmd)
		}
		parent.AddCommand(cmd)
		return cmd
	}
	leaf(root, "status", "检查通信工具安装和登录状态", "", 0)
	leaf(root, "login", "登录通信工具", "", 0).Long = "登录通信工具。\n\n在 Windows 独立 CMD 窗口完成认证，已登录时直接返回。"
	install := leaf(root, "install", "安装或更新通信工具 CLI", "# 确认全局安装\nml message install --yes\n\n# 更新已安装的工具\nml message install --upgrade --yes", 0)
	install.Long = "安装或更新通信工具 CLI。\n\n需要 Windows、Node.js、npm 和已启用的企业安装源。先核对安装源和证书设置，再确认全局安装。"
	install.Flags().Bool("yes", false, "确认全局安装")
	install.Flags().Bool("upgrade", false, "更新已安装的工具")
	install.Flags().Bool("reinstall", false, "重新安装工具")
	install.MarkFlagsMutuallyExclusive("upgrade", "reinstall")
	for _, k := range messageKinds {
		c := leaf(search, k.Input+" KEYWORD", "搜索通信工具"+k.Label, "# 查询"+k.Label+"\nml message search "+k.Input+" KEYWORD\n\n# 选择一个结果\nml message search "+k.Input+" KEYWORD --select", 1)
		c.Flags().Bool("select", false, "选择一个结果，不发送消息")
	}
	pick := leaf(root, "pick [KEYWORD]", "选择通信工具接收对象并预览消息", "# 从标准输入读取正文并选择接收对象\nml message pick --text-stdin < message.txt\n\n# 优先搜索群组\nml message pick KEYWORD --type group --text-stdin < message.txt\n\n# 仅选择群组并核对文件名\nml message pick KEYWORD --type group --file LOCAL_PATH", 0)
	pick.Args = maximumArgs(1)
	pick.Long = "选择通信工具接收对象并预览消息。\n\n仅返回选择结果，不发送消息。图片和文件只显示文件名。使用 DSH 插件可切换联系人和群组并重新搜索。"
	pick.Flags().String("type", "person", "初始接收对象类型")
	setOptionHelp(pick, "type", "初始接收对象类型", messageKinds.labeledInputs()...)
	pick.Flags().Bool("text-stdin", false, "从标准输入读取预览正文")
	messageContentFlags(pick, "text-stdin")
	user := leaf(send, "user ACCOUNT", "向个人发送通信工具消息", "# 发送指定文本\nml message send user ACCOUNT --text \"请确认\"\n\n# 预览并确认发送\nml message send user ACCOUNT --text-stdin --confirm < message.txt\n\n# 确认后发送本地图片\nml message send user ACCOUNT --image LOCAL_PATH --confirm", 1)
	group := leaf(send, "group GROUP_ID", "向群组发送通信工具消息", "# 提醒指定成员\nml message send group GROUP_ID --text \"请确认\" --at ACCOUNT\n\n# 提醒所有成员\nml message send group GROUP_ID --text \"会议通知\" --at-all\n\n# 向群组发送本地文件\nml message send group GROUP_ID --file LOCAL_PATH", 1)
	for _, c := range []*cobra.Command{user, group} {
		f := c.Flags()
		f.String("text", "", "消息正文")
		f.Bool("text-stdin", false, "从标准输入读取正文，保留换行")
		f.String("sender-uid", "", "核对选择时的通信工具发送人 UID，变化时停止")
		messageContentFlags(c, "text", "text-stdin")
	}
	user.Long = "向个人发送通信工具消息。\n\n独立终端默认立即发送，DSH 内须确认。根据选择结果或生成内容发送时请加 --confirm。"
	user.Flags().Bool("confirm", false, "发送前预览并确认")
	group.Long = "向群组发送通信工具消息。\n\n需交互确认后发送。群内提醒仅适用于文本，提醒所有人会通知整个群组。"
	group.Flags().String("at", "", "需要提醒的群成员账号")
	group.Flags().Bool("at-all", false, "提醒群内所有成员")
	group.MarkFlagsMutuallyExclusive("at", "at-all")
	return root
}

func messageContentFlags(c *cobra.Command, textFlags ...string) {
	c.Flags().String("image", "", "本地图片路径")
	c.Flags().String("file", "", "本地文件路径")
	options := append(textFlags, "image", "file")
	c.MarkFlagsOneRequired(options...)
	c.MarkFlagsMutuallyExclusive(options...)
}

func msgValidID(s string) bool {
	return s != "" && !strings.HasPrefix(s, "-") && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) })
}
func parseMessage(cmd *cobra.Command, args []string) (msgInput, error) {
	f := cmd.Flags()
	str := func(k string) string { v, _ := f.GetString(k); return v }
	flag := func(k string) bool { v, _ := f.GetBool(k); return v }
	in := msgInput{action: cmd.Name(), kind: str("type"), text: str("text"), at: str("at"), uid: str("sender-uid"), choose: flag("select"), all: flag("at-all"), confirm: flag("confirm"), yes: flag("yes"), upgrade: flag("upgrade"), reinstall: flag("reinstall"), stdin: flag("text-stdin")}
	if o := str("output"); o != "json" && o != "table" && (o != "" || f.Changed("output")) {
		return in, errors.New("输出格式无效")
	}
	if cmd.Parent().Name() != "message" {
		in.kind, in.action = in.action, cmd.Parent().Name()
	}
	if in.action == "send" {
		in.target = args[0]
		if !msgValidID(in.target) || f.Changed("at") && !msgValidID(in.at) || f.Changed("sender-uid") && !msgValidID(in.uid) {
			return in, errors.New("请提供有效的账号或群号")
		}
		in.confirm = in.confirm || os.Getenv("DSH_SHELL") == "1" || os.Getenv("DSH_SESSION_ID") != "" || hasDSHAncestor() || in.kind == "group" || in.uid != ""
	} else if len(args) > 0 {
		in.keyword = strings.TrimSpace(args[0])
		if !validKeyword(in.keyword) {
			return in, errors.New("搜索关键词无效")
		}
	}
	if in.action == "pick" {
		k, ok := messageKinds.find(in.kind)
		if !ok {
			return in, errors.New("接收对象类型无效")
		}
		in.kind = k.APICode
	}
	for _, kind := range []string{"image", "file"} {
		if !f.Changed(kind) {
			continue
		}
		if in.at != "" || in.all {
			return in, errors.New("群内提醒仅适用于文本消息")
		}
		a, ok := inspectAttachment(kind, str(kind))
		if !ok {
			return in, errors.New(messageStates.Label("invalid_attachment"))
		}
		in.attachment = a
		return in, nil
	}
	if in.stdin {
		raw, e := io.ReadAll(cmd.InOrStdin())
		if e != nil {
			return in, errors.New("读取正文失败")
		}
		in.text = string(raw)
	}
	if in.action == "send" || in.action == "pick" {
		if strings.TrimSpace(in.text) == "" || !utf8.ValidString(in.text) || strings.IndexByte(in.text, 0) >= 0 {
			return in, errors.New("正文须为非空的有效 UTF-8 文本")
		}
	}
	return in, nil
}
func validKeyword(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.HasPrefix(s, "-") && !strings.ContainsFunc(s, unicode.IsControl)
}
func (r msgResult) write(cmd *cobra.Command) error {
	r.Message = messageStates.Label(r.Status)
	if r.Status == "login_unavailable" {
		r.Message = "请在本机 CMD 运行 " + r.CLI + " auth login"
	}
	if r.Status == "confirmation_required" {
		if cmd.Name() == "install" {
			r.Message = "请核对安装源和证书设置，同意后加 --yes 全局安装"
		} else {
			r.Message = "请使用支持消息发送的 DSH 插件或交互终端确认发送"
		}
	}
	if agentMode(cmd) {
		r.Fields = map[string]string{"status": messageStates.FieldDescForValues("通信工具状态", []string{r.Status})}
	}
	format, _ := cmd.Flags().GetString("output")
	w := cmd.OutOrStdout()
	if format == "json" {
		if err := output.JSON(w, r); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(w, r.Message)
		if r.Expires > 0 {
			fmt.Fprintf(w, "剩余有效期 %d 分 %d 秒\n", r.Expires/60, r.Expires%60)
		}
		for _, field := range [][2]string{{"工具", r.Tool}, {"版本", r.Version}, {"环境", r.Environment}, {"UID", r.UID}, {"安装包", r.Package}, {"指定版本", r.InstallVersion}, {"安装源", r.Registry}, {"安装指南", r.InstallURL}, {"接收对象", r.Target}, {"消息 ID", strings.Join(r.IDs, ", ")}, {"发送时间", r.Time}, {"结果码", r.Code}} {
			if field[1] != "" {
				fmt.Fprintln(w, field[0], wikiText(field[1]))
			}
		}
		if r.More {
			fmt.Fprintln(w, "仅返回部分候选，请缩小搜索范围")
		}
		if r.Insecure {
			fmt.Fprintln(w, "注意：安装时将关闭证书校验")
		}
		if r.Selected != nil {
			r.Items = []msgContact{*r.Selected}
		}
		if len(r.Items) > 0 {
			if err := msgTable(w, r.Kind, r.Items, false); err != nil {
				return err
			}
		}
	}
	switch r.Status {
	case "attachment_ready", "success", "selected", "sent", "ready", "already_installed", "install_success", "login_success", "refresh_pending":
		return nil
	}
	return silentExit(1)
}
func msgTable(w io.Writer, kind string, items []msgContact, number bool) error {
	heads := []string{"姓名", "账号", "部门"}
	if kind == "group" {
		heads = []string{"群号", "群名", "群主"}
	}
	if number {
		heads = append([]string{"序号"}, heads...)
	}
	var rows [][]string
	for i, c := range items {
		cells := c.cells(kind)
		if number {
			cells = append([]string{fmt.Sprint(i + 1)}, cells...)
		}
		rows = append(rows, cells)
	}
	if kind == "group" && !number {
		return output.LineColoredIDTable(w, heads, rows, nil, 0)
	}
	return output.Table(w, heads, rows)
}
