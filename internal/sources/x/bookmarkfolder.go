package x

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// BriefFolder is the folder of the user's bookmarks whose posts are
// picks for the brief, as Tim named it on 22 December 2026. Capitals do
// not matter. While there is none, every bookmark is a pick.
const BriefFolder = "Brief"

// X gives a folder's posts, and the folders, at most folderPage at a
// time whatever it is asked for, and has been seen to stop there with
// more in the folder and no word of it, in an order it does not say. So
// the folder only says which of the new bookmarks are in it, and one it
// may be keeping quiet about counts as if there were no folder.
const (
	folderPage  = 20
	folderPages = 5
)

// inFolder says which of the posts ids are in the folder for the brief,
// and whether the others are surely not: not when there is no such
// folder, or X would not show it whole.
func (b Bookmarks) inFolder(ctx context.Context, budget sources.Budget, owner Owner, ids []string) (in map[string]bool, sure bool, err error) {
	in = map[string]bool{}
	page, err := b.askFolder(ctx, budget, owner, "", "")
	if err != nil {
		return in, false, unlessUnread(ctx, err)
	}
	folder := ""
	for _, f := range page.Data {
		if strings.EqualFold(strings.TrimSpace(f.Name), BriefFolder) {
			folder = f.ID
			break
		}
	}
	if folder == "" {
		return in, false, nil
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	token := ""
	for range folderPages {
		if page, err = b.askFolder(ctx, budget, owner, folder, token); err != nil {
			return in, false, unlessUnread(ctx, err)
		}
		for _, p := range page.Data {
			if want[p.ID] {
				in[p.ID] = true
			}
		}
		if len(in) == len(want) {
			return in, true, nil
		}
		if page.Meta.Next == "" {
			// A full first page with no next one may not be all.
			return in, token != "" || page.returned < folderPage, nil
		}
		token = page.Meta.Next
	}
	return in, false, nil
}

// unlessUnread is err when the read is to be tried again at the next
// Collect: stopped, over the budget, or X down for a moment. A folder X
// will not show is no reason to lose the bookmarks, and gives nil.
func unlessUnread(ctx context.Context, err error) error {
	if ctx.Err() != nil || errors.Is(err, store.ErrOverBudget) || sources.Passing(err) {
		return err
	}
	return nil
}

// folderList is X's answer with the folders of the bookmarks, or with
// the posts in one, which have a number and no name.
type folderList struct {
	Data []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"data"`
	Meta struct {
		Next string `json:"next_token"`
	} `json:"meta"`
	// returned is how many X gave, one with no number among them too.
	returned int
}

func parseFolder(doc []byte) (folderList, error) {
	var l folderList
	if json.Unmarshal(doc, &l) != nil {
		return folderList{returned: returned(doc)}, ErrNotX
	}
	l.returned = len(l.Data)
	kept := l.Data[:0]
	for _, d := range l.Data {
		if number.MatchString(d.ID) {
			kept = append(kept, d)
		}
	}
	l.Data = kept
	return l, nil
}

// askFolder asks X for the folders of the bookmarks, or for the posts
// in folder, from token on. Its price list does not name either, so each
// thing returned is held and counted as a post, its highest price for a
// thing that is no account.
func (b Bookmarks) askFolder(ctx context.Context, budget sources.Budget, owner Owner, folder, token string) (folderList, error) {
	const want = folderPage * PostCost
	held := budget.Hold(want)
	if held < want {
		budget.Spend(held, 0)
		return folderList{}, store.ErrOverBudget
	}
	api := b.API
	if api == "" {
		api = API
	}
	address := api + "/2/users/" + url.PathEscape(owner.User) + "/bookmarks/folders"
	if folder != "" {
		address += "/" + url.PathEscape(folder)
	}
	if token != "" {
		address += "?" + url.Values{"pagination_token": {token}}.Encode()
	}
	ans, err := sources.Fetch(ctx, b.Client, sources.Call{Address: address, Header: http.Header{"Authorization": {"Bearer " + owner.Token}}})
	if err != nil {
		budget.Spend(held, 0)
		return folderList{}, err
	}
	l, err := parseFolder(ans.Body)
	budget.Spend(held, min(int64(l.returned)*PostCost, held))
	return l, err
}
