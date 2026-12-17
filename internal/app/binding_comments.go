package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

func applyThreadDTO(cell *dto.CellDTO, tc *workbook.ThreadComment) {
	if tc == nil {
		return
	}
	cell.HasThread = true
	cell.ThreadResolved = tc.Resolved
	cell.ThreadCount = 1 + len(tc.Replies)
	text := strings.TrimSpace(tc.Text)
	if text == "" {
		return
	}
	preview := text
	if author := strings.TrimSpace(tc.Author); author != "" {
		preview = author + ": " + text
	}
	if runes := []rune(preview); len(runes) > 160 {
		preview = string(runes[:157]) + "..."
	}
	cell.ThreadPreview = preview
}

func (a *App) currentCommentAuthorLocked() string {
	if name := strings.TrimSpace(a.settings.UserName); name != "" {
		return name
	}
	if a.wb != nil {
		if name := strings.TrimSpace(a.wb.Author); name != "" {
			return name
		}
	}
	return "OpenGrid"
}

func (a *App) nextThreadGUIDLocked() string {
	a.nextID++
	return fmt.Sprintf("{%08X-0000-4000-8000-%012X}", uint32(a.nextID), uint64(a.nextID))
}

// AddThreadComment starts or replaces the root text of an Excel 365 threaded comment on (r, c).
func (a *App) AddThreadComment(sheetID string, r, c int32, text string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkRangeEditableLocked(sheetID, rangeOf(r, c, r, c)); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	ref := coord.CellRef{Row: r, Col: c}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		if sh.Threads[ref] == nil {
			return a.mutationRespLocked(sheetID, false), nil
		}
		cs, err := a.history.Execute(a.wb, &command.SetThreadCommentCommand{
			SheetID: sheetID,
			Ref:     ref,
			Next:    nil,
			Name:    "Delete Thread Comment",
		})
		if err != nil {
			return dto.MutationResponse{}, err
		}
		return a.mutationRespLocked(cs.SheetID, true), nil
	}
	next := &workbook.ThreadComment{
		ID:        a.nextThreadGUIDLocked(),
		Author:    a.currentCommentAuthorLocked(),
		Text:      trimmed,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	cs, err := a.history.Execute(a.wb, &command.SetThreadCommentCommand{
		SheetID: sheetID,
		Ref:     ref,
		Next:    next,
		Name:    "Add Thread Comment",
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ReplyThreadComment appends a reply to the threaded comment on (r, c).
func (a *App) ReplyThreadComment(sheetID string, r, c int32, text string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkRangeEditableLocked(sheetID, rangeOf(r, c, r, c)); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return dto.MutationResponse{}, fmt.Errorf("reply text cannot be empty")
	}
	ref := coord.CellRef{Row: r, Col: c}
	tc := sh.Threads[ref]
	if tc == nil {
		return dto.MutationResponse{}, fmt.Errorf("no threaded comment at %s", ref.String())
	}
	next := tc.Clone()
	next.Replies = append(next.Replies, workbook.ThreadReply{
		ID:        a.nextThreadGUIDLocked(),
		Author:    a.currentCommentAuthorLocked(),
		Text:      trimmed,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	next.Resolved = false
	cs, err := a.history.Execute(a.wb, &command.SetThreadCommentCommand{
		SheetID: sheetID,
		Ref:     ref,
		Next:    next,
		Name:    "Reply Thread Comment",
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ResolveThreadComment marks the threaded comment on (r, c) resolved or open.
func (a *App) ResolveThreadComment(sheetID string, r, c int32, resolved bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkRangeEditableLocked(sheetID, rangeOf(r, c, r, c)); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	ref := coord.CellRef{Row: r, Col: c}
	tc := sh.Threads[ref]
	if tc == nil {
		return dto.MutationResponse{}, fmt.Errorf("no threaded comment at %s", ref.String())
	}
	next := tc.Clone()
	next.Resolved = resolved
	cs, err := a.history.Execute(a.wb, &command.SetThreadCommentCommand{
		SheetID: sheetID,
		Ref:     ref,
		Next:    next,
		Name:    "Resolve Thread Comment",
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// DeleteThreadComment removes the threaded comment chain on (r, c).
func (a *App) DeleteThreadComment(sheetID string, r, c int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkRangeEditableLocked(sheetID, rangeOf(r, c, r, c)); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	ref := coord.CellRef{Row: r, Col: c}
	if sh.Threads[ref] == nil {
		return a.mutationRespLocked(sheetID, false), nil
	}
	cs, err := a.history.Execute(a.wb, &command.SetThreadCommentCommand{
		SheetID: sheetID,
		Ref:     ref,
		Next:    nil,
		Name:    "Delete Thread Comment",
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ListThreadComments returns all threaded comments on sheetID sorted top-to-bottom, left-to-right.
func (a *App) ListThreadComments(sheetID string) []dto.ThreadCommentDTO {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil || len(sh.Threads) == 0 {
		return []dto.ThreadCommentDTO{}
	}
	refs := make([]coord.CellRef, 0, len(sh.Threads))
	for ref, tc := range sh.Threads {
		if tc != nil {
			refs = append(refs, ref)
		}
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Row != refs[j].Row {
			return refs[i].Row < refs[j].Row
		}
		return refs[i].Col < refs[j].Col
	})
	out := make([]dto.ThreadCommentDTO, 0, len(refs))
	for _, ref := range refs {
		tc := sh.Threads[ref]
		replies := make([]dto.ThreadReplyDTO, len(tc.Replies))
		for i, rp := range tc.Replies {
			replies[i] = dto.ThreadReplyDTO{
				ID:        rp.ID,
				Author:    rp.Author,
				Text:      rp.Text,
				CreatedAt: rp.CreatedAt,
			}
		}
		out = append(out, dto.ThreadCommentDTO{
			Row:       ref.Row,
			Col:       ref.Col,
			Addr:      ref.String(),
			ID:        tc.ID,
			Author:    tc.Author,
			Text:      tc.Text,
			CreatedAt: tc.CreatedAt,
			Resolved:  tc.Resolved,
			Replies:   replies,
		})
	}
	return out
}
