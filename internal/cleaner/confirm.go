package cleaner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"devlemon/internal/i18n"
	"devlemon/internal/model"
)

func (p *Plan) Review() string {
	var b strings.Builder
	fmt.Fprintf(&b, i18n.T("Logical %s · allocated %s · shared blocks and snapshots can reduce recovery.\n", "逻辑大小 %s · 分配空间 %s · 共享块和快照可能减少回收量。\n"), model.FormatBytes(p.LogicalBytes), model.FormatBytes(p.AllocatedBytes))
	for _, a := range p.Actions {
		fmt.Fprintf(&b, "[%s] %s · %q\n", a.Risk, model.FormatBytes(a.EstimatedBytes), a.Title)
		for _, path := range a.Paths {
			fmt.Fprintf(&b, "  %q\n", path)
		}
		fmt.Fprintf(&b, "  %s\n", a.Recovery.Note)
		if a.PruneEmptyUpTo != "" {
			fmt.Fprintf(&b, i18n.T("  Prune empty parents (including .DS_Store) below %q\n", "  移除 %q 下的空父目录（含 .DS_Store）\n"), a.PruneEmptyUpTo)
		}
	}
	return b.String()
}

// The fingerprint binds a preview, not user consent. There is no stdin,
// --yes, environment variable or agent-supplied flag to bypass this prompt.
func confirm(ctx context.Context, p *Plan) error {
	title := fmt.Sprintf(i18n.T("Permanently delete %d items? Estimated: %s", "永久删除 %d 项？预计释放 %s"), len(p.Actions), model.FormatBytes(p.EstimatedBytes))
	review := p.Review()
	cancelled := errors.New(i18n.T("Cleanup not authorized", "清理未获授权"))
	if runtime.GOOS == "darwin" {
		// Pass data as separate argv, not executable script text. Put Cancel first
		// so pressing Return or closing the window cannot approve a deletion.
		cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", approvalDialog, "--", title, review, i18n.T("Cancel", "取消"), i18n.T("Delete permanently", "永久删除"))
		out, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("%w: %v", cancelled, err)
		}
		switch strings.TrimSpace(string(out)) {
		case "1001": // NSAlertSecondButtonReturn
			return nil
		case "1000": // NSAlertFirstButtonReturn
			return cancelled
		default:
			return fmt.Errorf("%w: unexpected dialog response", cancelled)
		}
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return cancelled
	}
	defer tty.Close()
	fmt.Fprintf(tty, "%s\n%s\n%s %s: ", title, review, i18n.T("Type to confirm:", "输入以下字符确认："), p.ID[:10])
	var answer string
	if _, err := fmt.Fscanln(tty, &answer); err != nil || answer != p.ID[:10] {
		return cancelled
	}
	return nil
}

const approvalDialog = `
ObjC.import('AppKit')
function run(args) {
 const app = $.NSApplication.sharedApplication
 app.setActivationPolicy($.NSApplicationActivationPolicyAccessory)
 const alert = $.NSAlert.alloc.init
 alert.messageText = 'DevLemon · ' + args[0]
 alert.alertStyle = $.NSAlertStyleWarning
 const scroll = $.NSScrollView.alloc.initWithFrame($.NSMakeRect(0,0,610,300))
 scroll.hasVerticalScroller = true
 const text = $.NSTextView.alloc.initWithFrame($.NSMakeRect(0,0,590,300))
 text.editable = false
 text.verticallyResizable = true
 text.string = args[1]
 scroll.documentView = text
 alert.accessoryView = scroll
 alert.addButtonWithTitle(args[2])
 alert.addButtonWithTitle(args[3])
 app.activateIgnoringOtherApps(true)
 // NSModalResponse can be boxed by the Objective-C bridge.
 return String(Number(alert.runModal))
}
`
