package lsp

import (
	"strings"
	"sync"

	"github.com/hilthontt/luascript/v3/internal/docs"
)

var keywords = strings.Fields(`
	and break do else elseif end false for function goto if in local nil not or
	repeat return then true until while match enum defer try catch throw
	continue struct type`)

// catalog is what completion and hover offer, derived from internal/docs.
type catalog struct {
	top     []completionItem            // keywords, globals and modules
	members map[string][]completionItem // by module or library name
	hover   map[string]string           // markdown by name or module.name
}

// builtins is built on first use: the other subcommands never need it.
var builtins = sync.OnceValue(func() *catalog {
	c := &catalog{members: map[string][]completionItem{}, hover: map[string]string{}}
	for _, kw := range keywords {
		c.top = append(c.top, completionItem{Detail: "keyword", Kind: itemKeyword, Label: kw})
	}

	// The first of two entries with one name wins.
	seen := map[string]bool{}
	add := func(item completionItem) {
		if !seen[item.Label] {
			seen[item.Label] = true
			c.top = append(c.top, item)
			c.hover[item.Label] = hoverText(item)
		}
	}
	if t, ok := docs.LookupTopic("_G"); ok {
		for _, item := range topicItems(*t) {
			add(item)
		}
	}
	for _, t := range docs.Topics(docs.KindModule) {
		add(completionItem{`require("` + t.Name + `")`, markdown(t.Title), itemModule, t.Name})
	}
	for _, t := range docs.Topics(docs.KindLibrary) {
		add(completionItem{t.Name, markdown(t.Title), itemModule, t.Name})
	}

	for _, t := range docs.All() {
		if t.Kind == docs.KindCore || len(t.Entries) == 0 {
			continue
		}
		c.members[t.Name] = topicItems(t)
		for _, item := range c.members[t.Name] {
			c.hover[t.Name+"."+item.Label] = hoverText(item)
		}
	}
	for _, kw := range keywords {
		if _, ok := c.hover[kw]; ok {
			continue
		}
		c.hover[kw] = "`" + kw + "` — luascript keyword."
		if _, e, ok := docs.LookupMember("syntax", kw); ok {
			c.hover[kw] = hoverText(entryItem(*e))
		}
	}
	return c
})

func topicItems(t docs.Topic) []completionItem {
	items := make([]completionItem, len(t.Entries))
	for i, e := range t.Entries {
		items[i] = entryItem(e)
	}
	return items
}

func entryItem(e docs.Entry) completionItem {
	doc := e.Summary
	if e.Detail != "" {
		doc += "\n\n" + e.Detail
	}
	kind := itemFunction
	switch e.Kind {
	case docs.EntryConstant:
		kind = itemConstant
	case docs.EntryField:
		kind = itemField
	case docs.EntryKeyword:
		kind = itemKeyword
	}
	return completionItem{e.Signature, markdown(doc), kind, e.Name}
}

func hoverText(item completionItem) string {
	return "```luascript\n" + item.Detail + "\n```\n\n" + item.Documentation.Value
}
