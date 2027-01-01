package app

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatStorageSource supplies the room list and message paging behind the
// chat room storage page. *network.Client implements it.
//
// LightHouse exposes no dedicated storage-usage endpoint: per-room message
// totals come from the X-Total header of GET /messager/chat/{id}/messages,
// and export pages the same endpoint.
type ChatStorageSource interface {
	ListChatRooms(ctx context.Context) ([]network.ChatRoom, error)
	ListChatMessagesPage(ctx context.Context, roomID string, offset, take int) (network.ChatMessagePage, error)
}

// chatStorageExportBatch is how many messages one export page requests.
const chatStorageExportBatch = 500

// chatStorageStat is one room's row: the room and its server-side message
// count.
type chatStorageStat struct {
	room  network.ChatRoom
	count int
}

// chatStorageExportMessage is one message in an exported JSON/CSV row.
type chatStorageExportMessage struct {
	ID        string     `json:"id"`
	RoomID    string     `json:"room_id"`
	SenderID  string     `json:"sender_id"`
	Sender    string     `json:"sender"`
	Type      string     `json:"type"`
	Content   string     `json:"content"`
	CreatedAt time.Time  `json:"created_at"`
	EditedAt  *time.Time `json:"edited_at,omitempty"`
}

// openChatStorage opens the chat room storage page.
func (a *App) openChatStorage() {
	a.pushRoute(pathChatStorage)
}

// chatExportMessages converts fetched messages to export rows.
func chatExportMessages(messages []network.ChatMessage, roomID string) []chatStorageExportMessage {
	rows := make([]chatStorageExportMessage, 0, len(messages))
	for _, m := range messages {
		id := m.EffectiveRoomID()
		if id == "" {
			id = roomID
		}
		rows = append(rows, chatStorageExportMessage{
			ID:        m.ID,
			RoomID:    id,
			SenderID:  m.SenderAccountID(),
			Sender:    m.SenderName(),
			Type:      m.Type,
			Content:   m.Content,
			CreatedAt: m.CreatedAt,
			EditedAt:  m.EditedAt,
		})
	}
	return rows
}

// encodeChatExportJSON renders export rows as indented JSON.
func encodeChatExportJSON(rows []chatStorageExportMessage) (string, error) {
	if rows == nil {
		rows = []chatStorageExportMessage{}
	}
	raw, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// encodeChatExportCSV renders export rows as CSV with the same columns
// Solian's export uses.
func encodeChatExportCSV(rows []chatStorageExportMessage) string {
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	_ = w.Write([]string{"ID", "Room ID", "Sender ID", "Sender", "Type", "Content", "Created At", "Edited At"})
	for _, r := range rows {
		edited := ""
		if r.EditedAt != nil {
			edited = r.EditedAt.UTC().Format(time.RFC3339)
		}
		_ = w.Write([]string{
			r.ID, r.RoomID, r.SenderID, r.Sender, r.Type, r.Content,
			r.CreatedAt.UTC().Format(time.RFC3339), edited,
		})
	}
	w.Flush()
	return sb.String()
}

// chatStoragePage renders Solian's ChatRoomStorageScreen using the server's
// message statistics: the total message count, each room's message count,
// and per-room JSON/CSV export of its messages.
func (a *App) chatStoragePage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(ChatStorageSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	rooms := ui.NewSignalFunc[[]network.ChatRoom](nil, nil)
	counts := ui.NewSignalFunc[map[string]int](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadErr := ui.NewSignal("")
	exporting := ui.NewSignal("")
	exportOpen := ui.NewSignal(false)
	exportRoom := ui.NewSignalFunc[*network.ChatRoom](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func(initial bool) {
		if !canFetch {
			return
		}
		if !initial {
			loading.Set(true)
			loadErr.Set("")
		}
		go func() {
			list, err := src.ListChatRooms(ctx)
			if err != nil {
				c.Post(func() {
					loading.Set(false)
					loadErr.Set(err.Error())
				})
				return
			}
			stats := make(map[string]int, len(list))
			sem := make(chan struct{}, 4)
			var wg sync.WaitGroup
			var mu sync.Mutex
			for _, room := range list {
				wg.Add(1)
				go func(roomID string) {
					defer wg.Done()
					sem <- struct{}{}
					page, err := src.ListChatMessagesPage(ctx, roomID, 0, 1)
					<-sem
					if err != nil {
						return
					}
					mu.Lock()
					stats[roomID] = page.Total
					mu.Unlock()
				}(room.ID)
			}
			wg.Wait()
			c.Post(func() {
				loading.Set(false)
				loadErr.Set("")
				rooms.Set(list)
				counts.Set(stats)
			})
		}()
	}
	if canFetch {
		load(true)
	}

	startExport := func(room network.ChatRoom, format string) {
		if !canFetch || exporting.Peek() != "" {
			return
		}
		exportOpen.Set(false)
		exporting.Set(room.ID)
		roomID := room.ID
		go func() {
			var all []network.ChatMessage
			off := 0
			for {
				page, err := src.ListChatMessagesPage(ctx, roomID, off, chatStorageExportBatch)
				if err != nil {
					c.Post(func() {
						exporting.Set("")
						showSnackbar(c, err.Error())
					})
					return
				}
				all = append(all, page.Messages...)
				off += len(page.Messages)
				if len(page.Messages) < chatStorageExportBatch {
					break
				}
				if page.Total > 0 && len(all) >= page.Total {
					break
				}
			}
			sort.SliceStable(all, func(i, j int) bool {
				return all[i].CreatedAt.Before(all[j].CreatedAt)
			})
			rows := chatExportMessages(all, roomID)
			content := ""
			if format == "csv" {
				content = encodeChatExportCSV(rows)
			} else {
				data, err := encodeChatExportJSON(rows)
				if err != nil {
					c.Post(func() {
						exporting.Set("")
						showSnackbar(c, err.Error())
					})
					return
				}
				content = data
			}
			c.Post(func() {
				exporting.Set("")
				c.WriteClipboard(content)
				showSnackbar(c, locales.CopiedToClipboard())
			})
		}()
	}

	myID := ""
	if me := a.session.me.Peek(); me != nil {
		myID = me.ID
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.SettingsChatRoomStorage(), iui.GlyphIcon(icons.MaterialCloud), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(false) })
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialCloud),
						Title: locales.ChatSignInTitle(),
						Body:  locales.ChatSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get() && len(rooms.Get()) == 0:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case loadErr.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(false) },
										})
									},
								})
							default:
								allRooms := rooms.Get()
								countMap := counts.Get()
								stats := make([]chatStorageStat, 0, len(allRooms))
								total := 0
								for _, room := range allRooms {
									n := countMap[room.ID]
									total += n
									if n > 0 {
										stats = append(stats, chatStorageStat{room: room, count: n})
									}
								}
								sort.SliceStable(stats, func(i, j int) bool {
									if stats[i].count != stats[j].count {
										return stats[i].count > stats[j].count
									}
									return stats[i].room.ID < stats[j].room.ID
								})
								if len(stats) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialChat),
										Title: locales.SettingsNoChatMessages(),
									})
									return
								}
								head := ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
									s.Justify(s.SpaceBetween), s.Padding(4, 4),
								))
								head.Children(func() {
									ui.Text(locales.SettingsTotalMessages()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
										s.TextColor(iui.BaseContent),
									))
									ui.Text(strconv.Itoa(total)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
										s.TextColor(iui.Primary),
									))
								})
								for _, stat := range stats {
									st := stat
									title := st.room.TitleFor(myID)
									if strings.TrimSpace(title) == "" {
										title = locales.SettingsUnknownRoom()
									}
									avatarURL := ""
									if f := st.room.AvatarFile(myID); f != nil {
										avatarURL = chatFileURL(a.session.server, f)
									}
									row := ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
										s.Gap(10), s.Padding(8, 12), s.Radius(iui.RadiusCard),
										s.Background(iui.CardBg),
									))
									row.Children(func() {
										av := ui.Box().Style(s.Of(s.Width(34), s.Height(34), s.NoShrink(true)))
										av.Children(func() {
											remoteAvatar(title, avatarURL, iui.AvatarOptions{Size: iui.AvatarSm})
										})
										ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
												s.MinWidth(0),
											)).Children(func() {
												ui.Text(title).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent), s.SingleLine(true),
												))
												if st.room.EncryptionMode != 0 {
													iui.GlyphIcon(icons.MaterialLock).Element(13).Style(s.Of(
														s.Width(13), s.Height(13), s.TextColor(iui.Primary),
														s.NoShrink(true),
													))
												}
											})
											ui.Text(locales.SettingsMessageCount(st.count)).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
											))
										})
										exportLabel := locales.SettingsExportChat() + " · " + title
										iui.IconButton(exportLabel, iui.GlyphIcon(icons.MaterialDownload), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Tooltip:  exportLabel,
											Disabled: exporting.Get() != "",
											OnClick: func() {
												cp := st.room
												exportRoom.Set(&cp)
												exportOpen.Set(true)
											},
										})
									})
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Export format dialog.
	ui.Dynamic(func() {
		iui.Dialog(exportOpen, iui.DialogOptions{
			Title:      locales.SettingsExportChat(),
			CloseLabel: locales.Close(),
			MaxWidth:   420,
			MaxHeight:  480,
		}, func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(10, 10, 14, 10), s.Gap(6),
			)).Children(func() {
				exportOption("JSON", locales.SettingsExportJsonDesc(), func() {
					if r := exportRoom.Peek(); r != nil {
						startExport(*r, "json")
					}
				})
				exportOption("CSV", locales.SettingsExportCsvDesc(), func() {
					if r := exportRoom.Peek(); r != nil {
						startExport(*r, "csv")
					}
				})
			})
		})
	})
}

// exportOption draws one export-format row in the export dialog.
func exportOption(title, description string, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent),
			))
			ui.Text(description).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
		iui.GlyphIcon(icons.MaterialDownload).Element(18).Style(s.Of(
			s.Width(18), s.Height(18), s.TextColor(iui.Dim), s.NoShrink(true),
		))
	})
}
