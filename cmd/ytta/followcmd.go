package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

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
		req = follow.Request{Pane: pane, File: t.File, Needle: t.Needle, Line: t.Line}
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
	c := tmux.FromEnv()
	if *pane != "" {
		if kind, err := c.Run("display-message", "-p", "-t", *pane, "#{@ytta_editor}#{@ytta_sidebar}"); err == nil && strings.TrimSpace(kind) != "" {
			return say(c, "ytta: editor follow works in an agent's pane")
		}
	}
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
	state := "off"
	if on {
		state = "on"
	}
	where, flag := "all panes", []string{"set-option", "-gu", "@ytta_follow_all"}
	if on {
		flag = []string{"set-option", "-g", "@ytta_follow_all", "1"}
	}
	flags := [][]string{flag}
	if *pane != "" {
		err, where = follow.SetPane(root, *pane, on), "this pane"
		flags = [][]string{{"set-option", "-p", "-t", *pane, "@ytta_follow_pane", state}}
		followed, _ := c.PaneOption(*pane, "@ytta_followed")
		switch {
		case on && followed == "":
			flags = append(flags, []string{"set-option", "-w", "-t", *pane, "@ytta_followed", *pane})
		case !on && followed == *pane:
			flags = append(flags, []string{"set-option", "-wu", "-t", *pane, "@ytta_followed"})
		}
	} else {
		err = follow.SetAll(root, on)
	}
	if err != nil {
		return err
	}
	_ = c.Batch(flags)
	return say(c, fmt.Sprintf("ytta: editor follow %s (%s)", state, where))
}

func say(c tmux.Client, msg string) error {
	if os.Getenv("TMUX") != "" {
		_, err := c.Run("display-message", "-d", "1500", msg)
		return err
	}
	fmt.Println(msg)
	return nil
}
