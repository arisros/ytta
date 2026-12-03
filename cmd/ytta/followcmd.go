package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/arisros/ytta/internal/agent"
	"github.com/arisros/ytta/internal/follow"
	"github.com/arisros/ytta/internal/hook"
	"github.com/arisros/ytta/internal/store"
	"github.com/arisros/ytta/internal/tmux"
)

func startFollow(raw []byte, p hook.Payload, pane string) error {
	if pane == "" {
		return nil
	}
	a, ok := agent.For(p.Agent)
	if !ok {
		return nil
	}
	var req follow.Request
	if action, _ := a.Map(p, 0); action == hook.End {
		if p.EndReason == "clear" {
			return nil
		}
		req = follow.Request{Pane: pane, Close: true}
	} else if a.Edit != nil {
		t, ok := a.Edit(raw)
		if !ok {
			return nil
		}
		req = follow.Request{Pane: pane, File: t.File, Needle: t.Needle}
	} else {
		return nil
	}
	if !follow.Wanted(store.Root(), pane) {
		return nil
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	return follow.Start(bin, req)
}

func runFollow(args []string) error {
	if len(args) > 0 && args[0] == "run" {
		var req follow.Request
		if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
			return err
		}
		err := follow.Run(tmux.FromEnv(), store.Root(), req)
		if err != nil {
			logView("follow: "+err.Error(), nil)
		}
		return err
	}
	if len(args) > 0 && args[0] == "editor" {
		if len(args) != 2 {
			return errors.New("usage: ytta follow editor <command>")
		}
		return follow.Choose(store.Root(), args[1])
	}
	fs := flag.NewFlagSet("follow", flag.ContinueOnError)
	pane := fs.String("pane", "", "change only this pane")
	if len(args) == 0 {
		return errors.New("usage: ytta follow on|off|toggle [--pane P]")
	}
	mode := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	root := store.Root()
	var on bool
	switch mode {
	case "on":
		on = true
	case "off":
	case "toggle":
		on = !follow.Wanted(root, *pane)
	default:
		return errors.New("usage: ytta follow on|off|toggle [--pane P]")
	}
	var err error
	where := "all panes"
	if *pane != "" {
		err, where = follow.SetPane(root, *pane, on), "this pane"
	} else {
		err = follow.SetAll(root, on)
	}
	if err != nil {
		return err
	}
	state := "off"
	if on {
		state = "on"
	}
	msg := fmt.Sprintf("ytta: editor follow %s (%s)", state, where)
	if os.Getenv("TMUX") != "" {
		_, err = tmux.FromEnv().Run("display-message", "-d", "1500", msg)
		return err
	}
	fmt.Println(msg)
	return nil
}
