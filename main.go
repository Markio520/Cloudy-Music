// Package main 为 Cloudy Music 桌面端主程序入口。
package main

import (
	"log"
	"os"

	"github.com/Markio520/Cloudy-Music/internal/app"
	"github.com/Markio520/Cloudy-Music/internal/automix"
	"github.com/Markio520/Cloudy-Music/internal/lxhost"
	"github.com/Markio520/Cloudy-Music/internal/lxworker"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--cloudy-lx-worker" {
		if !lxhost.WorkerRestricted() || lxworker.Run(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	// Started by the app to run the models of smart transitions: it
	// answers on its pipes and quits, and never opens a window.
	if automix.IsHelper(os.Args) {
		automix.RunHelper()
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
