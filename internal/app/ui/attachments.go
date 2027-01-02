package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// FileFetchSource fetches an attachment's bytes for an in-app preview: a
// text document's body or an audio file to decode. *network.Client
// implements it; test stubs may too.
type FileFetchSource interface {
	FetchFile(ctx context.Context, url string, limit int64) ([]byte, error)
}

var _ FileFetchSource = (*network.Client)(nil)

const (
	// attachmentTextLimit bounds how much of a text document the inline
	// preview reads.
	attachmentTextLimit = 512 << 10
	// attachmentDocMaxWidth matches Solian's non-media attachment column.
	attachmentDocMaxWidth float32 = 460
)

// attachmentGroup splits a post's or message's attachments the way Solian
// does: lightbox media (pictures and videos), inline audio, and documents.
type attachmentGroup struct {
	media []network.Attachment
	audio []network.Attachment
	docs  []network.Attachment
}

// splitAttachments groups attachments for rendering.
func (a *App) splitAttachments(atts []network.Attachment) attachmentGroup {
	var g attachmentGroup
	for _, att := range atts {
		url := network.AttachmentURL(a.session.Server, att)
		switch {
		case att.IsLightboxMedia() && url != "":
			g.media = append(g.media, att)
		case att.IsAudio() && url != "":
			g.audio = append(g.audio, att)
		default:
			g.docs = append(g.docs, att)
		}
	}
	return g
}

// fetchAttachment reads a previewable attachment's bytes through the active
// source when it can fetch files, falling back to a plain HTTP client.
func (a *App) fetchAttachment(ctx context.Context, url string, limit int64) ([]byte, error) {
	if src, ok := a.session.QuerySource().(FileFetchSource); ok {
		return src.FetchFile(ctx, url, limit)
	}
	return network.NewClient(a.session.Server).FetchFile(ctx, url, limit)
}

// attachmentThumbnailURL is the server's thumbnail variant of a media
// attachment: the video's poster frame.
func attachmentThumbnailURL(server string, att network.Attachment) string {
	return driveFileAppendQuery(network.AttachmentURL(server, att), "thumbnail=true")
}

// attachmentOriginalURL is the original-quality variant of a media
// attachment: the drive file's original bytes rather than the compressed
// preview, with any thumbnail marker dropped. The other query parameters
// stay untouched, so signed storage addresses keep working.
func attachmentOriginalURL(server string, att network.Attachment) string {
	base := strings.TrimSpace(network.AttachmentURL(server, att))
	if base == "" {
		return ""
	}
	head, raw, _ := strings.Cut(base, "?")
	params := make([]string, 0, 4)
	hasOriginal := false
	for _, seg := range strings.Split(raw, "&") {
		if seg == "" {
			continue
		}
		key, _, _ := strings.Cut(seg, "=")
		switch key {
		case "thumbnail":
			continue
		case "original":
			hasOriginal = true
			params = append(params, "original=true")
		default:
			params = append(params, seg)
		}
	}
	if !hasOriginal {
		params = append(params, "original=true")
	}
	return head + "?" + strings.Join(params, "&")
}

// attachmentDisplayName is the filename shown on a card, falling back to
// the localized media kind or "attachment".
func attachmentDisplayName(locale string, att network.Attachment) string {
	msgs := locales.In(locale)
	if name := strings.TrimSpace(att.Name); name != "" {
		return name
	}
	switch {
	case att.IsImage():
		return msgs.KindImage()
	case att.IsVideo():
		return msgs.KindVideo()
	case att.IsAudio():
		return msgs.KindAudio()
	}
	return msgs.AttachmentFallbackName()
}

// attachmentExtension is the clean uppercase extension label shown on file
// cards, as Solian's fileExtensionLabel.
func attachmentExtension(att network.Attachment) string {
	name := strings.TrimSpace(att.Name)
	if i := strings.LastIndexByte(name, '.'); i >= 0 && i < len(name)-1 {
		ext := strings.TrimSpace(name[i+1:])
		if len(ext) > 0 && len(ext) <= 8 {
			return strings.ToUpper(ext)
		}
	}
	mime := strings.ToLower(strings.TrimSpace(att.MimeType))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	if i := strings.IndexByte(mime, '/'); i >= 0 {
		sub := mime[i+1:]
		if j := strings.IndexByte(sub, '+'); j >= 0 {
			sub = sub[:j]
		}
		if sub != "" && sub != "octet-stream" {
			return strings.ToUpper(sub)
		}
	}
	return "FILE"
}

// attachmentFileKind names a non-media attachment's kind for its accessible
// label, as "PDF", "Text" or "File".
func attachmentFileKind(locale string, att network.Attachment) string {
	msgs := locales.In(locale)
	mime := strings.ToLower(strings.TrimSpace(att.MimeType))
	switch {
	case att.IsVideo():
		return msgs.KindVideo()
	case att.IsAudio():
		return msgs.KindAudio()
	case strings.HasPrefix(mime, "text/") || attachmentIsMarkdown(att):
		return msgs.KindText()
	case mime == "application/pdf":
		return msgs.KindPdf()
	default:
		return msgs.KindFile()
	}
}

// attachmentKindIcon picks the file card's glyph from its MIME type and
// extension, matching Solian's describeFileCategory.
func attachmentKindIcon(att network.Attachment) iui.Icon {
	mime := strings.ToLower(strings.TrimSpace(att.MimeType))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	ext := attachmentExtension(att)
	has := func(want ...string) bool {
		for _, w := range want {
			if ext == strings.ToUpper(w) {
				return true
			}
		}
		return false
	}
	switch {
	case mime == "application/pdf" || ext == "PDF":
		return iui.GlyphIcon(icons.MaterialPictureAsPdf)
	case strings.Contains(mime, "zip") || strings.Contains(mime, "rar") || strings.Contains(mime, "tar") ||
		strings.Contains(mime, "gzip") || has("zip", "rar", "7z", "tar", "gz", "bz2", "xz"):
		return iui.GlyphIcon(icons.MaterialFolderZip)
	case strings.Contains(mime, "spreadsheet") || strings.Contains(mime, "excel") || has("xls", "xlsx", "csv", "ods"):
		return iui.GlyphIcon(icons.MaterialTableChart)
	case strings.Contains(mime, "presentation") || strings.Contains(mime, "powerpoint") || has("ppt", "pptx", "key", "odp"):
		return iui.GlyphIcon(icons.MaterialSlideshow)
	case strings.Contains(mime, "word") || strings.Contains(mime, "document") || has("doc", "docx", "rtf", "odt"):
		return iui.GlyphIcon(icons.MaterialDescription)
	case attachmentIsMarkdown(att) || strings.HasPrefix(mime, "text/"):
		return iui.GlyphIcon(icons.MaterialArticle)
	case attachmentIsCode(att):
		return iui.GlyphIcon(icons.MaterialCode)
	case attachmentIsStructured(att):
		return iui.GlyphIcon(icons.MaterialDataObject)
	case att.IsAudio():
		return iui.GlyphIcon(icons.MaterialAudioFile)
	case att.IsVideo():
		return iui.GlyphIcon(icons.MaterialMovie)
	case att.IsImage():
		return iui.GlyphIcon(icons.MaterialImage)
	default:
		return iui.GlyphIcon(icons.MaterialAttachFile)
	}
}

// attachmentExtLower is the lowercase extension of the attachment's name.
func attachmentExtLower(att network.Attachment) string {
	name := strings.TrimSpace(att.Name)
	if i := strings.LastIndexByte(name, '.'); i >= 0 && i < len(name)-1 {
		return strings.ToLower(strings.TrimSpace(name[i+1:]))
	}
	return ""
}

// attachmentIsMarkdown reports whether the file is Markdown.
func attachmentIsMarkdown(att network.Attachment) bool {
	ext := attachmentExtLower(att)
	mime := strings.ToLower(strings.TrimSpace(att.MimeType))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	return ext == "md" || ext == "markdown" || ext == "mdx" || ext == "mkd" ||
		mime == "text/markdown" || mime == "text/x-markdown"
}

// attachmentIsCode reports whether the file is source code shown as text.
func attachmentIsCode(att network.Attachment) bool {
	switch attachmentExtLower(att) {
	case "dart", "js", "mjs", "cjs", "ts", "tsx", "jsx", "py", "go", "rs", "java", "kt", "kts",
		"swift", "c", "h", "cpp", "cc", "hpp", "cs", "sh", "bash", "zsh", "fish", "ps1", "rb",
		"php", "css", "scss", "less", "sql", "lua", "r", "scala", "ex", "exs", "vue", "svelte",
		"html", "htm", "xhtml", "gradle", "cmake", "dockerfile", "makefile":
		return true
	}
	return false
}

// attachmentIsStructured reports whether the file is JSON, XML or YAML.
func attachmentIsStructured(att network.Attachment) bool {
	switch attachmentExtLower(att) {
	case "json", "jsonl", "xml", "yaml", "yml", "toml":
		return true
	}
	mime := strings.ToLower(strings.TrimSpace(att.MimeType))
	return mime == "application/json" || mime == "application/xml" || mime == "text/xml" ||
		mime == "application/x-yaml" || mime == "text/yaml"
}

// attachmentIsText reports whether Solian shows the file's source inline: a
// text MIME type or a Markdown, code, structured or plain-text extension.
func attachmentIsText(att network.Attachment) bool {
	mime := strings.ToLower(strings.TrimSpace(att.MimeType))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	if strings.HasPrefix(mime, "text/") {
		return true
	}
	if attachmentIsMarkdown(att) || attachmentIsCode(att) || attachmentIsStructured(att) {
		return true
	}
	switch attachmentExtLower(att) {
	case "txt", "log", "ini", "env", "conf", "cfg", "properties", "gitignore", "editorconfig", "license", "readme":
		return true
	}
	return false
}

// attachmentDuration reads a video's or audio's length from the server's
// file_meta media probe, in seconds.
func attachmentDuration(att network.Attachment) time.Duration {
	if att.FileMeta == nil {
		return 0
	}
	seconds := 0.0
	found := false
	read := func(meta map[string]any) {
		if found || meta == nil {
			return
		}
		for _, key := range []string{"duration"} {
			raw, ok := meta[key]
			if !ok {
				continue
			}
			switch v := raw.(type) {
			case float64:
				seconds, found = v, true
			case float32:
				seconds, found = float64(v), true
			case int:
				seconds, found = float64(v), true
			case int64:
				seconds, found = float64(v), true
			case string:
				if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					seconds, found = n, true
				}
			}
		}
	}
	if media, ok := att.FileMeta["media"].(map[string]any); ok {
		if format, ok := media["format"].(map[string]any); ok {
			read(format)
		}
		read(media)
	}
	read(att.FileMeta)
	if !found || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

// attachmentResolutionLabel names a video's resolution as Solian's badge
// does: 4K, 1440p, 1080p, 720p or the short side's pixels.
func attachmentResolutionLabel(att network.Attachment) string {
	if att.Width <= 0 || att.Height <= 0 {
		return ""
	}
	short := min(att.Width, att.Height)
	switch {
	case short >= 2160:
		return "4K"
	case short >= 1440:
		return "1440p"
	case short >= 1080:
		return "1080p"
	case short >= 720:
		return "720p"
	case short >= 240:
		return fmt.Sprintf("%.0fp", short)
	}
	return ""
}

// compactDuration formats a duration as m:ss or h:mm:ss.
func compactDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	h, m, sec := total/3600, (total/60)%60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// attachmentMediaLabel names a picture or video card for assistive
// technology.
func attachmentMediaLabel(locale string, att network.Attachment) string {
	msgs := locales.In(locale)
	name := strings.TrimSpace(att.Name)
	if name == "" {
		name = msgs.AttachmentFallbackName()
	}
	if att.IsVideo() {
		return msgs.ViewVideo(name)
	}
	return msgs.ViewImage(name)
}

// attachmentMediaLayers paints a media card: the BlurHash backdrop, the
// picture or the video's thumbnail with its play badge, duration and
// resolution overlays.
func (a *App) attachmentMediaLayers(att network.Attachment, fit ui.Fit, maxSide int) {
	url := network.AttachmentURL(a.session.Server, att)
	bh := att.BlurHash()
	coverURL := url
	if att.IsVideo() {
		coverURL = attachmentThumbnailURL(a.session.Server, att)
	}
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
	)).Children(func() {
		pic := netimage.Image(coverURL, netimage.Options{
			Placeholder: iui.Base300,
			Fit:         fit,
			MaxSide:     maxSide,
			Blurhash:    bh,
		})
		pic.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	})
	if !att.IsVideo() {
		return
	}
	// Video thumbnail overlays: centered play badge, duration and
	// resolution pills along the bottom edge.
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Align(s.Center), s.Justify(s.Center),
	)).PassThrough(true).Children(func() {
		badge := ui.Box().Style(s.Of(
			s.Width(44), s.Height(44), s.Radius(22),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(iui.MediaChromeBg),
		)).AccessHidden(true)
		badge.Children(func() {
			iui.FilledGlyphIcon(icons.MaterialPlayArrow).Element(26).Style(s.TextColor(iui.MediaChromeFg))
		})
	})
	dur := attachmentDuration(att)
	res := attachmentResolutionLabel(att)
	if dur <= 0 && res == "" {
		return
	}
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(6),
	)).PassThrough(true).Children(func() {
		pill := func(text string) {
			ui.Box().Style(s.Of(
				s.Padding(3, 7), s.Radius(iui.RadiusChip), s.Background(iui.MediaChromeBg),
			)).Children(func() {
				ui.Text(text).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold),
					s.TextColor(iui.MediaChromeFg),
				))
			})
		}
		if res != "" {
			pill(res)
		}
		if dur > 0 {
			pill(compactDuration(dur))
		}
	})
}

// attachmentMediaButton wraps a media preview in its clickable, hero-tagged
// card.
func (a *App) attachmentMediaButton(att network.Attachment, hero any, label string, style s.Attr, fit ui.Fit, maxSide int, onOpen func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Style(style)
	if hero != nil {
		ui.Hero(hero, btn, ui.HeroOptions{Animation: iui.HeroMotion, ScaleContent: true})
	}
	btn.OnClick(onOpen)
	btn.Children(func() {
		a.attachmentMediaLayers(att, fit, maxSide)
	})
	return btn
}

// attachmentFileCard renders a document as Solian's file card: kind glyph,
// filename, extension and size, with a chevron opening the file's detail.
func (a *App) attachmentFileCard(att network.Attachment, compact bool) ui.Element {
	c := ui.Current()
	locale := c.Locale()
	msgs := locales.In(locale)
	name := attachmentDisplayName(locale, att)
	meta := attachmentExtension(att)
	if att.Size > 0 {
		meta += " · " + formatFileSize(att.Size)
	}
	card := ui.ButtonBase().Label(msgs.AttachmentLabel(attachmentFileKind(locale, att), name)).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusInput),
		s.Background(iui.Base200Soft),
		s.Hover(s.Background(iui.PillBg)), s.Pressed(s.Background(iui.Base300)),
		iui.CardMotion,
	))
	card.OnClick(func() { a.openAttachment(att) })
	card.Children(func() {
		box := ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.Radius(11), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), s.Background(iui.PrimarySoft),
		))
		box.Children(func() {
			a.attachmentKindGlyph(att).Element(21).Style(s.TextColor(iui.Primary))
		})
		col := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).PassThrough(true)
		col.Children(func() {
			ui.Text(name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Text(meta).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(
			s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(iui.Faint),
		))
	})
	return card
}

// attachmentKindGlyph returns the file card glyph for att.
func (a *App) attachmentKindGlyph(att network.Attachment) iui.Icon {
	return attachmentKindIcon(att)
}

// openAttachment opens an attachment's file detail page when it has a drive
// id (the server's attachment ids are file ids), or its URL in the browser.
func (a *App) openAttachment(att network.Attachment) {
	if id := strings.TrimSpace(att.ID); id != "" {
		a.openFileDetail(id)
		return
	}
	if url := network.AttachmentURL(a.session.Server, att); url != "" {
		if c := ui.Current(); c != nil {
			c.OpenURL(url)
		}
	}
}

// attachmentTextCard renders a text document inline, as Solian's
// SolarRemoteFilePreview does: a header with its extension, name and size,
// and the first lines of its Markdown or source.
func (a *App) attachmentTextCard(att network.Attachment) ui.Element {
	c := ui.Current()
	locale := c.Locale()
	msgs := locales.In(locale)
	url := network.AttachmentURL(a.session.Server, att)
	if url == "" || !attachmentIsText(att) {
		return a.attachmentFileCard(att, false)
	}
	name := attachmentDisplayName(locale, att)
	ext := attachmentExtension(att)
	markdown := attachmentIsMarkdown(att)
	type previewState struct {
		loading bool
		content string
		err     bool
	}
	state := ui.NewSignal(previewState{loading: true})
	seq := 0
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	load := func(showLoading bool) {
		cancel()
		seq++
		mine := seq
		if showLoading {
			state.Set(previewState{loading: true})
		}
		ctx, stop := context.WithCancel(context.Background())
		cancel = stop
		go func() {
			data, err := a.fetchAttachment(ctx, url, attachmentTextLimit)
			if ctx.Err() != nil {
				return
			}
			content := ""
			if err == nil {
				content = truncateTextPreview(string(data), markdown)
			}
			c.Post(func() {
				if mine != seq {
					return
				}
				if err != nil {
					state.Set(previewState{err: true})
					return
				}
				state.Set(previewState{content: content})
			})
		}()
	}
	load(false)

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(260), s.Radius(iui.RadiusCard),
		s.Background(iui.Base200Soft), s.Overflow(s.Clip),
	))
	card.Children(func() {
		header := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(42),
			s.Align(s.Center), s.Gap(8), s.Padding(0, 12),
			s.Background(iui.Base300.Alpha(0.55)),
		)).PassThrough(true)
		header.Children(func() {
			ui.Box().Style(s.Of(
				s.Padding(2, 7), s.Radius(iui.RadiusChip), s.Background(iui.PrimarySoft),
			)).Children(func() {
				ui.Text(ext).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Bold),
					s.TextColor(iui.Primary),
				))
			})
			ui.Text(name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			))
			if att.Size > 0 {
				ui.Text(formatFileSize(att.Size)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.NoShrink(true),
				))
			}
			iui.IconButton(msgs.FilePreviewOpenFile(), iui.GlyphIcon(icons.MaterialOpenInFull), iui.ButtonOptions{
				Kind: iui.KindQuiet, Size: iui.SizeXSmall, OnClick: func() { a.openAttachment(att) },
			})
		})
		body := ui.Box().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)))
		body.Children(func() {
			ui.Dynamic(func() {
				st := state.Get()
				switch {
				case st.loading:
					ui.Box().Style(s.Of(
						s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						ui.Text(msgs.Loading()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
				case st.err:
					ui.Box().Style(s.Of(
						s.Width(s.Fill), s.Height(s.Fill), s.Gap(8),
						s.Align(s.Center), s.Justify(s.Center), s.Padding(16),
					)).Children(func() {
						ui.Text(msgs.AttachmentPreviewFailed()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
						))
						iui.Button(msgs.Retry(), iui.ButtonOptions{
							Size: iui.SizeXSmall, OnClick: func() { load(true) },
						})
					})
				case strings.TrimSpace(st.content) == "":
					ui.Box().Style(s.Of(
						s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						ui.Text(msgs.AttachmentPreviewFailed()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
				case markdown:
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12, 12, 16))).Children(func() {
						iui.MarkdownContent(st.content, a.shell.md)
					})
				default:
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12, 12, 16))).Children(func() {
						ui.Text(st.content).Style(s.Of(
							iui.MonoStyle, s.FontSize(12), s.TextColor(iui.BaseContent),
							s.LineHeight(1.55),
						))
					})
				}
			})
			// Fade the last lines into the card so clipped text reads as
			// continuing, as Solian's inline file preview does.
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(28),
				ui.GradientFill(ui.LinearGradient{
					Angle: 180,
					From:  iui.Base200.Alpha(0),
					To:    iui.Base200,
				}),
			)).PassThrough(true)
		})
	})
	return card
}

// truncateTextPreview keeps the first lines/bytes of a document for its
// inline card, ending in an ellipsis when it cut text off.
func truncateTextPreview(text string, markdown bool) string {
	maxLines := 18
	maxBytes := 4096
	if markdown {
		maxLines = 80
		maxBytes = 8192
	}
	cut := false
	if len(text) > maxBytes {
		text = text[:maxBytes]
		cut = true
	}
	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		cut = true
	}
	out := strings.Join(lines, "\n")
	if cut {
		out = strings.TrimRight(out, "\n") + "\n…"
	}
	return out
}

// attachmentDocument builds the document preview for one non-media
// attachment: inline text when Solian previews its source, else the file
// card.
func (a *App) attachmentDocument(att network.Attachment, compact bool) ui.Element {
	if attachmentIsText(att) && network.AttachmentURL(a.session.Server, att) != "" {
		return a.attachmentTextCard(att)
	}
	return a.attachmentFileCard(att, compact)
}
