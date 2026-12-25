package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestTitleFromBuildMetadata(t *testing.T) {
	var project struct {
		Name string
		Info struct{ ProductVersion string }
	}
	data, err := os.ReadFile("wails.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &project); err != nil {
		t.Fatal(err)
	}
	if got, want := title(), project.Name+" "+project.Info.ProductVersion; got != want || project.Info.ProductVersion == "" {
		t.Fatalf("title %q does not match packaged app %q", got, want)
	}
}

func TestOperationLock(t *testing.T) {
	a := newApp()
	a.startup(context.Background())
	if !a.begin(false) {
		t.Fatal("could not start operation")
	}
	if a.begin(true) || !a.beforeClose(context.Background()) {
		t.Fatal("transfer could be interrupted")
	}
	a.end()
	if !a.begin(true) || a.beforeClose(context.Background()) {
		t.Fatal("background discovery prevented closing the window")
	}
	a.end()
	if a.beforeClose(context.Background()) || a.begin(false) {
		t.Fatal("new work accepted during shutdown")
	}
}
