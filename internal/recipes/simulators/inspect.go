//go:build darwin

package simulators

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/romus/space/pkg/recipe"
)

// runtimeJSON is one image in "simctl runtime list -j".
type runtimeJSON struct {
	Identifier        string `json:"identifier"`
	RuntimeIdentifier string `json:"runtimeIdentifier"`
	Version           string `json:"version"`
	Build             string `json:"build"`
	SizeBytes         int64  `json:"sizeBytes"`
	LastUsedAt        string `json:"lastUsedAt"`
	Deletable         *bool  `json:"deletable"` // absent: nothing says it stays
}

// deviceJSON is one device in "simctl list devices -j".
type deviceJSON struct {
	UDID         string `json:"udid"`
	Name         string `json:"name"`
	State        string `json:"state"`
	DataPath     string `json:"dataPath"`
	DataPathSize int64  `json:"dataPathSize"`
	LastUsedAt   string `json:"lastUsedAt"`
}

// when reads a time as simctl prints it. A thing that was never started has
// none.
func when(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// read runs a simctl command and decodes the JSON it prints.
func (r *Recipe) read(ctx context.Context, into any, argv []string) error {
	out, err := r.env.Run.Output(ctx, argv[0], argv[1:]...)
	if err == nil {
		err = json.Unmarshal(out, into)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", strings.Join(argv[1:], " "), err)
	}
	return nil
}

// Inspect lists the runtimes of the Mac and the devices of the device set.
// Nothing is part of the default selection.
func (r *Recipe) Inspect(ctx context.Context) ([]recipe.Item, error) {
	images := map[string]runtimeJSON{}
	if err := r.read(ctx, &images, runtimeCmd("list", "-j")); err != nil {
		return nil, err
	}
	var listed struct {
		Devices map[string][]deviceJSON `json:"devices"`
	}
	if err := r.read(ctx, &listed, r.simctl("list", "devices", "-j")); err != nil {
		return nil, err
	}

	// The version an identifier stands for comes from its newest image.
	names := map[string]string{}
	for _, im := range images {
		if cur, ok := names[im.RuntimeIdentifier]; !ok || older(cur, im.Version) {
			names[im.RuntimeIdentifier] = im.Version
		}
	}
	for group, version := range names {
		names[group] = platform(group) + " " + version
	}

	var items []recipe.Item
	for _, im := range images {
		it := recipe.Item{
			ID: im.Identifier, Group: im.RuntimeIdentifier, Title: platform(im.RuntimeIdentifier) + " " + im.Version,
			Bytes: im.SizeBytes, Kind: recipe.Special, ModTime: when(im.LastUsedAt),
			Meta: map[string]string{MetaKind: KindRuntime, MetaName: names[im.RuntimeIdentifier], MetaBuild: im.Build},
		}
		if im.Deletable != nil && !*im.Deletable {
			it.Locked = "part of Xcode"
		}
		items = append(items, it)
	}
	for group, devices := range listed.Devices {
		name, ok := names[group]
		if !ok {
			name = nameOf(group)
		}
		for _, d := range devices {
			it := recipe.Item{
				ID: d.UDID, Group: group, Title: d.Name, Path: filepath.Dir(d.DataPath),
				Bytes: d.DataPathSize, ModTime: when(d.LastUsedAt),
				Meta: map[string]string{MetaKind: KindDevice, MetaName: name},
			}
			if d.State != "" && d.State != "Shutdown" {
				it.Locked = strings.ToLower(d.State)
			}
			items = append(items, it)
		}
	}
	lockRuntimes(items)
	order(items)
	r.remember(items)
	return items, nil
}
