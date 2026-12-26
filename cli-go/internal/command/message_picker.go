package command

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const msgProtocol = "dsh-message-v1"

type msgFrame struct {
	AttachmentType string   `json:"attachmentType,omitempty"`
	AttachmentName string   `json:"attachmentName,omitempty"`
	AttachmentKey  string   `json:"attachmentKey,omitempty"`
	Tool           string   `json:"tool,omitempty"`
	Ticket         string   `json:"ticket,omitempty"`
	UID            string   `json:"uid,omitempty"`
	Environment    string   `json:"environment,omitempty"`
	ConfigID       string   `json:"configId,omitempty"`
	Protocol       string   `json:"protocol"`
	Session        string   `json:"sessionId"`
	ID             string   `json:"confirmationId"`
	Revision       int      `json:"revision"`
	Kind           string   `json:"kind"`
	Mode           string   `json:"mode"`
	Keyword        string   `json:"keyword"`
	Text           string   `json:"text"`
	Target         string   `json:"target"`
	At             string   `json:"at"`
	All            bool     `json:"all"`
	Error          string   `json:"error,omitempty"`
	Rows           []msgRow `json:"rows"`
}
type msgRow struct {
	ID    string   `json:"choiceId"`
	Cells []string `json:"cells"`
}
type msgAction struct {
	Protocol, ConfirmationID, Action, ChoiceID, Kind, Keyword string
	Revision                                                  int
}

func msgID() string                   { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (c msgContact) selectable() bool { return c.ID != "" }
func (r *msgResult) choose(index int) {
	if index < 0 || index >= len(r.Items) || !r.Items[index].selectable() {
		r.Status = "cancelled"
		return
	}
	r.Selected = &r.Items[index]
	r.Items = nil
	r.Status = "selected"
}
func interactMessage(cmd *cobra.Command, t msgTool, in msgInput, r *msgResult) {
	ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Minute)
	defer cancel()
	session := os.Getenv("DSH_SESSION_ID")
	defer func() {
		if ctx.Err() != nil {
			r.Status = "cancelled"
			r.Selected = nil
		}
		if r.Status != "selection_required" {
			r.More = false
			r.Items = nil
		}
	}()
	if in.confirm {
		r.Status = "confirmation_required"
	} else {
		r.Status = "selection_required"
	}
	if session != "" || os.Getenv("DSH_SHELL") == "1" || hasDSHAncestor() {
		if session == "" || os.Getenv("DSH_SHELL") != "1" || !hasDSHAncestor() {
			return
		}
		pipe, e := openConfirmationPipe()
		if e != nil {
			return
		}
		defer pipe.Close()
		stop := context.AfterFunc(ctx, func() { pipe.Close() })
		defer stop()
		exchangeMessage(ctx, pipe, session, t, in, r)
		return
	}
	if agentMode(cmd) {
		return
	}
	input, out, e := openConsole(in.stdin)
	if e != nil {
		return
	}
	defer input.Close()
	defer out.Close()
	stop := context.AfterFunc(ctx, func() { input.Close() })
	defer stop()
	lines := bufio.NewReader(input)
	if !in.confirm && len(r.Items) == 0 {
		fmt.Fprint(out, "输入搜索关键词（留空取消）：")
		text, err := lines.ReadString('\n')
		keyword := strings.TrimSpace(text)
		if err != nil || !validKeyword(keyword) {
			r.Status = "cancelled"
			return
		}
		t.search(ctx, keyword, r)
		if r.Status != "success" {
			return
		}
	}
	r.Status = "cancelled"
	if in.confirm {
		fmt.Fprintln(out, "发送到", in.kind, in.target)
		if in.at != "" {
			fmt.Fprintln(out, "提醒", in.at)
		}
		if in.all {
			fmt.Fprintln(out, "将提醒群内所有成员")
		}
	} else if msgTable(out, r.Kind, r.Items, true) != nil {
		return
	}
	if in.attachment.kind != "" {
		fmt.Fprintln(out, "附件", in.attachment.name)
	}
	if in.text != "" {
		fmt.Fprintln(out, "消息预览\n"+wikiText(in.text))
	}
	if in.confirm {
		fmt.Fprint(out, "输入 yes 确认发送：")
	} else {
		fmt.Fprint(out, "选择序号（留空取消）：")
	}
	if flushConsole(input) != nil {
		return
	}
	line, e := lines.ReadString('\n')
	if e != nil || ctx.Err() != nil {
		return
	}
	answer := strings.TrimSpace(line)
	if in.confirm {
		if answer == "yes" {
			r.Status = "confirmed"
		}
		return
	}
	if i, e := strconv.Atoi(answer); e == nil {
		r.choose(i - 1)
	}
}

// Only the live CLI owns the mapping from opaque choices to actual recipients.
func exchangeMessage(ctx context.Context, pipe io.ReadWriter, session string, t msgTool, in msgInput, r *msgResult) {
	frame := msgFrame{Tool: r.Tool, Protocol: msgProtocol, Session: session, ID: msgID(), Mode: in.action, Target: in.target, At: in.at, All: in.all, Text: in.text, Kind: in.kind, Keyword: in.keyword}
	frame.AttachmentName, frame.AttachmentType = in.attachment.name, in.attachment.kind
	if in.action == "send" && os.Getenv("ML_MESSAGE_TICKET") != "" {
		frame.AttachmentKey = in.attachment.key
		frame.Ticket = os.Getenv("ML_MESSAGE_TICKET")
		frame.UID, frame.Environment, frame.ConfigID = r.UID, r.Environment, r.ConfigID
	}
	reader := bufio.NewReaderSize(pipe, 16384)
	if len(r.Items) == 0 && frame.Keyword != "" {
		frame.Error = r.Message
	}
	for ctx.Err() == nil {
		frame.Rows = []msgRow{}
		for _, c := range r.Items {
			row := msgRow{Cells: c.cells(frame.Kind)}
			if c.selectable() {
				row.ID = msgID()
			}
			frame.Rows = append(frame.Rows, row)
		}
		data, e := json.Marshal(frame)
		if e != nil || len(data) >= 262144 {
			r.Status = "execution_error"
			return
		}
		if _, e = pipe.Write(append(data, '\n')); e != nil {
			return
		}
		if frame.Revision > 0 {
			r.Status = "cancelled"
		}
		line, e := reader.ReadSlice('\n')
		var a msgAction
		if e != nil || json.Unmarshal(line, &a) != nil || a.Protocol != msgProtocol || a.ConfirmationID != frame.ID || a.Revision != frame.Revision || ctx.Err() != nil {
			return
		}
		r.Status = "cancelled"
		switch a.Action {
		case "confirm":
			if in.confirm {
				r.Status = "confirmed"
			}
			return
		case "select":
			if in.confirm || a.ChoiceID == "" {
				return
			}
			for i, row := range frame.Rows {
				if row.ID == a.ChoiceID {
					r.choose(i)
					break
				}
			}
			return
		case "search":
			k, ok := messageKinds.find(a.Kind)
			if !ok || in.confirm || in.action == "search" && a.Kind != in.kind || !validKeyword(a.Keyword) {
				return
			}
			if !t.sameIdentity(ctx, r) {
				return
			}
			frame.Revision++
			frame.Keyword = a.Keyword
			frame.Kind = k.APICode
			r.Kind = k.APICode
			t.search(ctx, a.Keyword, r)
			frame.Error = ""
			if r.Status != "success" {
				frame.Error = messageStates.Label(r.Status)
			}
		default:
			return
		}
	}
}
