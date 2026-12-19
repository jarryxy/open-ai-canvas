package app

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"yingce/backend/internal/narration"
)

// Resolve names before applying model limits. Dropping a picture must never
// turn an ambiguous name into a reference to the remaining character.
func narrationMentionNames(shot narration.Shot, assets map[string]narration.Asset) map[string]string {
	names := map[string]string{}
	add := func(name, id string) {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, "[]\r\n") {
			return
		}
		if prior, ok := names[name]; ok && prior != id {
			names[name] = ""
			return
		}
		names[name] = id
	}
	identities := map[string][]string{}
	for _, id := range narration.VideoReferenceIDs(shot) {
		a, ok := assets[id]
		if !ok {
			continue
		}
		identity := narrationAssetIdentity(a, assets)
		identities[identity] = append(identities[identity], id)
		add(identity, id)
		add(a.Name, id)
		add(a.LookName, id)
		for _, alias := range a.Aliases {
			add(alias, id)
		}
		if parent, ok := assets[a.ParentID]; ok && a.ParentID != "" {
			add(parent.Name, id)
			for _, alias := range parent.Aliases {
				add(alias, id)
			}
		}
	}
	for name, ids := range identities {
		if names[name] == "" {
			sort.Strings(ids)
			for i, id := range ids {
				add(fmt.Sprintf("%s · %d", name, i+1), id)
			}
		}
	}
	names["@[上一段尾帧]"] = "continuation"
	for name, id := range shot.PromptBindings {
		if strings.Contains(shot.VideoPrompt, "@["+name+"]") {
			names["@["+name+"]"] = id
		}
	}
	return names
}

var narrationMentionPattern = regexp.MustCompile(`^(?:@\[([^\]\r\n]+)\]|@?(?:参考图|图)\s*[0-9]+)`)
var narrationExplicitMention = regexp.MustCompile(`@\[([^\]\r\n]+)\]`)

var narrationQuotedText = regexp.MustCompile(`^(?:“[^”\n]*”|"[^"\n]*"|「[^」\n]*」)`)

// Only bind tokens present in the accepted body. The server owns the mapping.
func bindNarrationMentions(shot *narration.Shot, assets []narration.Asset) {
	matches := narrationExplicitMention.FindAllStringSubmatch(shot.VideoPrompt, -1)
	if len(matches) == 0 {
		shot.PromptBindings = nil
		return
	}
	pool := make(map[string]narration.Asset, len(assets))
	for _, a := range assets {
		pool[a.ID] = a
	}
	names := narrationMentionNames(*shot, pool)
	shot.PromptBindings = map[string]string{}
	for _, match := range matches {
		if id := firstNonEmpty(names[match[0]], names[match[1]]); id != "" {
			shot.PromptBindings[match[1]] = id
		}
	}
}

func narrationRenderMentions(shot narration.Shot, assets map[string]narration.Asset, refs []any, soundMode string) string {
	names := narrationMentionNames(shot, assets)
	slots := map[string]int{}
	for i, id := range narrationReferenceIDs(refs) {
		slots[id] = i + 1
	}
	keys := []string{}
	for name := range names {
		if !strings.HasPrefix(name, "@[") && utf8.RuneCountInString(name) >= 2 && strings.Contains(shot.VideoPrompt, name) {
			keys = append(keys, name)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	var out strings.Builder
	text := strings.TrimSpace(shot.VideoPrompt)
	for len(text) > 0 {
		// 图号只用于画面指引，避免模型把自动追加的图号读成台词。
		if soundMode == narrationAudible {
			if quote := narrationQuotedText.FindString(text); quote != "" {
				out.WriteString(narrationExplicitMention.ReplaceAllString(quote, "$1"))
				text = text[len(quote):]
				continue
			}
		}
		var name, id string
		if match := narrationMentionPattern.FindStringSubmatch(text); match != nil {
			text = text[len(match[0]):]
			name = match[1]
			if name == "" {
				out.WriteString(match[0])
				continue
			}
			id = names[match[0]]
			if id == "" {
				id = names[name]
			}
		} else {
			for _, key := range keys {
				if strings.HasPrefix(text, key) {
					name, id = key, names[key]
					break
				}
			}
			if name == "" {
				_, n := utf8.DecodeRuneInString(text)
				out.WriteString(text[:n])
				text = text[n:]
				continue
			}
			text = text[len(name):]
		}
		out.WriteString(name)
		if slot := slots[id]; slot > 0 && !strings.HasPrefix(text, "（参考图") && !strings.HasPrefix(text, "(参考图") {
			fmt.Fprintf(&out, "（参考图%d）", slot)
		}
	}
	return out.String()
}
