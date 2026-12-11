package ui

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/dustin/go-humanize"
)

// Filling a bucket with objects that do not exist on disk is what a test of an
// endpoint starts with: how fast is it, what does the listing do with 10.000
// keys, does the lifecycle rule fire. This is the put-rand of sss.

// randomSpec is what the prompt asks for: how big and how many.
type randomSpec struct {
	size  int64
	count int
}

func (s randomSpec) String() string {
	return fmt.Sprintf("%d × %s", s.count, humanize.IBytes(uint64(max(0, s.size))))
}

// parseRandomSpec reads "10 MiB 100": the count is the last word, everything
// in front of it is the size. A size on its own means one object.
func parseRandomSpec(input string) (randomSpec, error) {
	fields := strings.Fields(input)
	if len(fields) == 0 {
		return randomSpec{}, fmt.Errorf("say how big and how many, e.g. %q", "1 MiB 10")
	}

	spec := randomSpec{count: 1}

	// "4 KiB" ends in a word, "4 KiB 10" in a number: only the number is a
	// count, the rest of the line is the size.
	if count, err := strconv.Atoi(fields[len(fields)-1]); err == nil && len(fields) > 1 {
		if count < 1 {
			return randomSpec{}, fmt.Errorf("a count of %d uploads nothing", count)
		}

		spec.count = count
		fields = fields[:len(fields)-1]
	}

	size := strings.Join(fields, " ")

	bytes, err := humanize.ParseBytes(size)
	if err != nil {
		return randomSpec{}, fmt.Errorf("%q is not a size", size)
	}

	if bytes > math.MaxInt64 {
		return randomSpec{}, fmt.Errorf("%q is not a size anybody has", size)
	}

	spec.size = int64(bytes)

	return spec, nil
}

// randomReader hands out size bytes of noise. Nothing is held in memory: the
// uploader reads it while it sends, so the size of an object is not the size
// of the process.
type randomReader struct {
	left int64
	src  *rand.Rand
}

func newRandomReader(size int64) *randomReader {
	return &randomReader{left: size, src: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))}
}

func (r *randomReader) Read(p []byte) (int, error) {
	if r.left <= 0 {
		return 0, io.EOF
	}

	if int64(len(p)) > r.left {
		p = p[:r.left]
	}

	var word [8]byte

	for i := 0; i < len(p); i += len(word) {
		binary.LittleEndian.PutUint64(word[:], r.src.Uint64())
		copy(p[i:], word[:])
	}

	r.left -= int64(len(p))

	return len(p), nil
}

// startRandomUpload puts count objects of random data into bucket/prefix.
func startRandomUpload(parent context.Context, client *s3.Client, bucket, prefix string, spec randomSpec) (*transfer, error) {
	if spec.count < 1 {
		return nil, fmt.Errorf("nothing to upload")
	}

	ctx, cancel := context.WithCancel(parent)

	transfer := &transfer{
		kind:   transferUpload,
		label:  fmt.Sprintf("%s of random data → s3://%s/%s", spec, bucket, prefix),
		events: make(chan tea.Msg, 16),
		cancel: cancel,
		total:  spec.count,
	}

	go runRandomUpload(ctx, client, transfer, bucket, prefix, spec)

	return transfer, nil
}

func runRandomUpload(ctx context.Context, client *s3.Client, transfer *transfer, bucket, prefix string, spec randomSpec) {
	defer close(transfer.events)

	report := &reporter{events: transfer.events, ctx: ctx, total: spec.count}
	uploader := manager.NewUploader(client)

	// one run, one set of keys: sorted the way they were written
	stamp := time.Now().Format("20060102-150405")
	digits := len(strconv.Itoa(spec.count))

	var uploaded int64

	for i := 1; i <= spec.count; i++ {
		if ctx.Err() != nil {
			break
		}

		key := fmt.Sprintf("%srand-%s-%0*d.bin", prefix, stamp, digits, i)

		report.startFile(key, spec.size)

		_, err := uploader.Upload(ctx, &s3.PutObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
			Body:   &countingReader{reader: newRandomReader(spec.size), reporter: report},
		})
		if err != nil {
			transfer.events <- transferDoneMsg{
				err:     transferErr(ctx, err),
				summary: summary("uploaded", report.done, spec.count, uploaded),
			}

			return
		}

		uploaded += spec.size
		report.finishFile()
	}

	transfer.events <- transferDoneMsg{
		err:     transferErr(ctx, nil),
		summary: summary("uploaded", report.done, spec.count, uploaded),
	}
}

// askRandomUpload opens a form for the destination and shape of the data.
func (m Model) askRandomUpload() (tea.Model, tea.Cmd) {
	if m.profileCfg.ReadOnly {
		m.status = "profile is read-only, upload blocked"

		return m, nil
	}

	if m.bucket == "" {
		m.status = "open a bucket first to upload into it"

		return m, nil
	}

	m.randomForm = newRandomUploadForm(m.theme, m.bucket, "rand/", m.width)

	return m, nil
}

// randomUploadPrefix makes a typed prefix behave like a directory. An empty
// prefix deliberately means the bucket root.
func randomUploadPrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	return prefix
}

// randomUploadForm keeps the destination and its shape together so they can
// be reviewed before any upload begins.
type randomUploadForm struct {
	bucket string
	prefix textinput.Model
	size   textinput.Model
	count  textinput.Model
	focus  int // index into fields
}

// The layout of the form, which view draws and cursor points into: a head of
// three lines, then one field per line behind a label of fixed width.
const (
	formHeadLines  = 3 // the title, the bucket and a blank line
	formLabelWidth = 8
)

var formLabels = []string{"prefix", "size", "count"}

func newRandomUploadForm(t theme, bucket, prefix string, width int) *randomUploadForm {
	inputWidth := max(12, min(48, width-22))

	form := &randomUploadForm{
		bucket: bucket,
		prefix: newInput(t, prefix, inputWidth),
		size:   newInput(t, "1 MiB", inputWidth),
		count:  newInput(t, "10", inputWidth),
	}
	form.prefix.Focus()

	return form
}

// fields are the inputs in the order they are shown, matching formLabels.
func (f *randomUploadForm) fields() []*textinput.Model {
	return []*textinput.Model{&f.prefix, &f.size, &f.count}
}

func (f *randomUploadForm) update(msg tea.Msg) (*randomUploadForm, tea.Cmd) {
	field := f.fields()[f.focus]

	var cmd tea.Cmd
	*field, cmd = field.Update(msg)

	return f, cmd
}

func (f *randomUploadForm) focusField(next int) {
	fields := f.fields()
	f.focus = (next + len(fields)) % len(fields)

	for i, field := range fields {
		if i == f.focus {
			field.Focus()
		} else {
			field.Blur()
		}
	}
}

func (f *randomUploadForm) view(t theme) string {
	rows := []string{
		t.accent.Render("random upload"),
		t.dim.Render("s3://" + f.bucket),
		"",
	}

	for i, field := range f.fields() {
		rows = append(rows, cell(formLabels[i], formLabelWidth, false)+field.View())
	}

	rows = append(rows, "", t.dim.Render("tab changes field · enter uploads · esc closes"))

	return t.form.Render(strings.Join(rows, "\n"))
}

// cursor is where the terminal cursor goes, relative to the top left corner
// of the box view draws.
func (f *randomUploadForm) cursor(t theme) *tea.Cursor {
	cursor := f.fields()[f.focus].Cursor()
	if cursor == nil {
		return nil
	}

	cursor.X += t.form.GetBorderLeftSize() + t.form.GetPaddingLeft() + formLabelWidth
	cursor.Y += t.form.GetBorderTopSize() + t.form.GetPaddingTop() + formHeadLines + f.focus

	return cursor
}

// handleRandomForm edits, closes, or submits the random-upload modal.
func (m Model) handleRandomForm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	form := m.randomForm
	switch msg.String() {
	case "esc":
		m.randomForm = nil
		return m, nil
	case "tab", "down":
		form.focusField(form.focus + 1)
		return m, nil
	case "shift+tab", "up":
		form.focusField(form.focus - 1)
		return m, nil
	case "enter":
		spec, err := parseRandomSpec(form.size.Value() + " " + form.count.Value())
		if err != nil {
			m.randomForm = nil
			m.err = fmt.Errorf("random upload: %w", err)
			return m, nil
		}
		if m.client == nil {
			m.randomForm = nil
			m.err = fmt.Errorf("random upload: choose a profile first")
			return m, nil
		}

		client, err := m.client.ForBucket(m.ctx, m.bucket)
		if err == nil {
			var transfer *transfer
			transfer, err = startRandomUpload(m.ctx, client, m.bucket, randomUploadPrefix(form.prefix.Value()), spec)
			if err == nil {
				m.randomForm = nil
				if m.view == viewPicker {
					m.view = m.prevView
				}
				return m, m.track(transfer)
			}
		}

		m.randomForm = nil
		m.err = fmt.Errorf("random upload: %w", err)
		return m, nil
	}

	var cmd tea.Cmd
	m.randomForm, cmd = form.update(msg)
	return m, cmd
}
