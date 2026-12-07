package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
)

type infoField struct {
	label  string
	value  string
	copy   string
	detail string // full text for the detail pane ("" = same as copy)
}

func buildFields(v *core.Video) []infoField {
	var fs []infoField
	add := func(label, value, copy, detail string) {
		if copy == "" {
			return
		}
		fs = append(fs, infoField{label: label, value: value, copy: copy, detail: detail})
	}
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }

	add("Title", v.Title, v.Title, "")
	add("URL", v.URL, v.URL, "")
	add("Video ID", v.ID, v.ID, "")
	ch := v.Channel
	if v.Verified {
		ch += " ✓"
	}
	chDetail := v.Channel
	if v.ChannelURL != "" {
		chDetail += "\n" + v.ChannelURL
	}
	add("Channel", ch, v.Channel, chDetail)
	if v.ChannelURL != "" {
		add("Channel URL", v.ChannelURL, v.ChannelURL, "")
	}
	if !v.Uploaded.IsZero() {
		add("Uploaded", v.Uploaded.Format("Mon, 2 Jan 2006"), v.Uploaded.Format("2006-01-02"), "")
	}
	if v.Duration > 0 {
		d := timecode.Format(v.Duration)
		add("Duration", d, d, fmt.Sprintf("%s (%.0f seconds)", d, v.Duration))
	}
	for _, n := range []struct {
		label string
		p     *int64
	}{{"Views", v.Views}, {"Likes", v.Likes}, {"Comments", v.Comments}, {"Subscribers", v.Subscribers}} {
		if n.p != nil {
			add(n.label, core.Grouped(*n.p), strconv.FormatInt(*n.p, 10), "")
		}
	}
	if len(v.Categories) > 0 {
		c := strings.Join(v.Categories, ", ")
		add("Category", c, c, "")
	}
	if len(v.Heights) > 0 {
		hs := make([]string, len(v.Heights))
		for i, h := range v.Heights {
			hs[i] = fmt.Sprintf("%dp", h)
		}
		q := strings.Join(hs, " ")
		add("Quality", q, q, "")
	}
	if len(v.Captions) > 0 {
		cs := make([]string, len(v.Captions))
		for i, c := range v.Captions {
			cs[i] = c.Label()
		}
		add("Captions", strings.Join(cs, ", "), strings.Join(cs, ", "), strings.Join(cs, "\n"))
	}
	if len(v.Tags) > 0 {
		tags := make([]string, len(v.Tags))
		for i, tg := range v.Tags {
			tags[i] = "#" + strings.ReplaceAll(tg, " ", "")
		}
		add("Tags", fmt.Sprintf("%d · %s", len(v.Tags), strings.Join(tags, " ")), strings.Join(v.Tags, ", "), strings.Join(tags, "  "))
	}
	if len(v.Chapters) > 0 {
		var b strings.Builder
		for _, c := range v.Chapters {
			fmt.Fprintf(&b, "%s %s\n", timecode.Format(c.Start), c.Title)
		}
		list := strings.TrimSpace(b.String())
		add("Chapters", fmt.Sprintf("%d · %s", len(v.Chapters), oneLine(list)), list, "")
	}
	if d := strings.TrimSpace(v.Description); d != "" {
		add("Description", oneLine(d), d, "")
	}
	if len(v.Raw) > 0 {
		var buf bytes.Buffer
		if json.Indent(&buf, v.Raw, "", "  ") == nil {
			add("Raw JSON", "everything yt-dlp knows · "+core.HumanBytes(int64(len(v.Raw))), buf.String(), "")
		}
	}
	return fs
}
