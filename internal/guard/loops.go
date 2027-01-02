package guard

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

// One wrong import can close a loop through a hundred correct files. The engine
// reports every link of the loop; a person needs the one that closed it.

// Small loops are shown whole: each of their files matters.
const smallLoop = 6

type changedKey struct{}

// changed lists the files that differ from a reference. It is asked only when a
// large loop appears.
type changed func(context.Context) map[string]bool

func withChanged(ctx context.Context, root string, args ...string) context.Context {
	return context.WithValue(ctx, changedKey{}, changed(func(ctx context.Context) map[string]bool {
		return differing(ctx, root, args...)
	}))
}

func differing(ctx context.Context, root string, args ...string) map[string]bool {
	out := map[string]bool{}
	diff, err := gitOutput(ctx, root, append([]string{"diff", "--name-only", "--relative", "-z"}, args...)...)
	if err != nil {
		return out
	}
	for _, name := range strings.Split(diff, "\x00") {
		out[name] = name != ""
	}
	return out
}

func changedFiles(ctx context.Context, root string) map[string]bool {
	if ask, ok := ctx.Value(changedKey{}).(changed); ok {
		return ask(ctx)
	}
	out := differing(ctx, root, "HEAD")
	if added, err := gitOutput(ctx, root, "ls-files", "--others", "--exclude-standard", "-z"); err == nil {
		for _, name := range strings.Split(added, "\x00") {
			out[name] = name != ""
		}
	}
	return out
}

// loop describes the links that were not listed.
type loop struct {
	files int
	alone bool // one link was found to be the cause
}

func (l loop) explain(i *Issue, en bool) {
	i.Title = fmt.Sprintf(text(en, "Ce lien ferme une boucle entre %d fichiers.", "This link closes a loop between %d files."), l.files)
	i.Fix = text(en, "Retirez ce lien, ou déplacez la partie commune dans un autre fichier. Ne modifiez pas les autres fichiers de la boucle.", "Remove this link, or move the shared part into another file. Do not change the other files of the loop.")
	if !l.alone {
		i.Title = fmt.Sprintf(text(en, "Ce lien fait partie d’une boucle entre %d fichiers.", "This link is part of a loop between %d files."), l.files)
		i.Fix = text(en, "Commencez par les liens ajoutés en dernier. Ne modifiez pas toute la boucle.", "Start with the links added last. Do not change the whole loop.")
	}
}

func place(f architecture.Finding) string {
	return fmt.Sprint(f.Code, "\x00", f.File, "\x00", f.Line, "\x00", f.Import, "\x00", f.Target)
}

type link struct{ from, to string }

// closing keeps, for each large new loop, the links that explain it.
func closing(ctx context.Context, root string, all, found []architecture.Finding) ([]architecture.Finding, map[string]loop) {
	var news []architecture.Finding
	for _, f := range found {
		if f.Code == "ARCH_FILE_CYCLE" && f.Target != "" {
			news = append(news, f)
		}
	}
	if len(news) == 0 {
		return found, nil
	}
	graph := map[string][]string{}
	for _, f := range all {
		if f.Code == "ARCH_FILE_CYCLE" && f.Target != "" {
			graph[f.File] = append(graph[f.File], f.Target)
		}
	}
	// A forbidden link that also closes the loop is one mistake with one fix.
	// If a loop remains without it, the loop is still shown.
	forbidden := map[link]bool{}
	for _, f := range found {
		if f.Code == "ARCH_DEPENDENCY_FORBIDDEN" && f.Target != "" {
			forbidden[link{f.File, f.Target}] = true
		}
	}
	if len(forbidden) > 0 {
		left := components(graph, forbidden)
		same := func(f architecture.Finding) bool {
			return f.Code == "ARCH_FILE_CYCLE" && f.Target != "" && (forbidden[link{f.File, f.Target}] || left[f.File] != left[f.Target])
		}
		found, news = slices.DeleteFunc(found, same), slices.DeleteFunc(news, same)
	}
	if len(news) <= smallLoop {
		return found, nil
	}
	groups := map[string][]architecture.Finding{}
	part := components(graph, nil)
	sizes := map[string]int{}
	for _, id := range part {
		sizes[id]++
	}
	for _, f := range news {
		groups[part[f.File]] = append(groups[part[f.File]], f)
	}
	kept, loops := map[string]bool{}, map[string]loop{}
	var recent map[string]bool
	for id, links := range groups {
		chosen := links
		if len(links) > smallLoop {
			if recent == nil {
				recent = changedFiles(ctx, root)
			}
			causes := causes(graph, links)
			if edited := edited(causes, recent); len(edited) > 0 {
				causes = edited
			}
			if len(causes) == 0 {
				causes = edited(links, recent)
			}
			if len(causes) > 0 && len(causes) < len(links) {
				chosen = causes
			}
			for _, f := range chosen {
				loops[place(f)] = loop{files: sizes[id], alone: len(chosen) == 1}
			}
		}
		for _, f := range chosen {
			kept[place(f)] = true
		}
	}
	return slices.DeleteFunc(found, func(f architecture.Finding) bool {
		return f.Code == "ARCH_FILE_CYCLE" && f.Target != "" && !kept[place(f)]
	}), loops
}

func edited(links []architecture.Finding, recent map[string]bool) []architecture.Finding {
	var out []architecture.Finding
	for _, f := range links {
		if recent[f.File] {
			out = append(out, f)
		}
	}
	return out
}

// causes returns the new links whose removal alone frees all the other new
// ones. Such a link belongs to every loop, so one loop gives all candidates.
func causes(graph map[string][]string, links []architecture.Finding) []architecture.Finding {
	one := shortest(graph, link{links[0].File, links[0].Target})
	var out []architecture.Finding
	for _, f := range links {
		candidate := link{f.File, f.Target}
		if !one[candidate] {
			continue
		}
		part := components(graph, map[link]bool{candidate: true})
		if !slices.ContainsFunc(links, func(other architecture.Finding) bool {
			o := link{other.File, other.Target}
			return o != candidate && part[o.from] == part[o.to]
		}) {
			out = append(out, f)
		}
	}
	return out
}

// shortest walks back from the end of a link to its start.
func shortest(graph map[string][]string, first link) map[link]bool {
	before := map[string]string{first.to: first.to}
	queue := []string{first.to}
	for len(queue) > 0 && before[first.from] == "" {
		at := queue[0]
		queue = queue[1:]
		for _, next := range graph[at] {
			if before[next] == "" {
				before[next] = at
				queue = append(queue, next)
			}
		}
	}
	out := map[link]bool{first: true}
	for at := first.from; at != first.to && before[at] != ""; at = before[at] {
		out[link{before[at], at}] = true
	}
	return out
}

// components names the loop of each file (Kosaraju), as if some links were gone.
func components(graph map[string][]string, without map[link]bool) map[string]string {
	reverse := map[string][]string{}
	var names []string
	seen := map[string]bool{}
	note := func(name string) {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	for from, targets := range graph {
		note(from)
		for _, to := range targets {
			note(to)
			if !without[link{from, to}] {
				reverse[to] = append(reverse[to], from)
			}
		}
	}
	sort.Strings(names)
	var order []string
	done := map[string]bool{}
	var visit func(string)
	visit = func(at string) {
		if done[at] {
			return
		}
		done[at] = true
		for _, to := range graph[at] {
			if !without[link{at, to}] {
				visit(to)
			}
		}
		order = append(order, at)
	}
	for _, name := range names {
		visit(name)
	}
	part := map[string]string{}
	for i := len(order) - 1; i >= 0; i-- {
		stack := []string{order[i]}
		for len(stack) > 0 {
			at := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if part[at] == "" {
				part[at] = order[i]
				stack = append(stack, reverse[at]...)
			}
		}
	}
	return part
}
