package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dustin/go-humanize"

	"nodemail/internal/config"
	"nodemail/internal/storage"
)

type refreshMsg struct{}
type pollResultMsg struct {
	err error
}

type Model struct {
	cfg               config.Config
	store             *storage.Store
	nodeID            string
	queue             []storage.Transfer
	stats             storage.QueueStats
	spool             []storage.SpoolFile
	unregisteredSpool int
	cursor            int
	err               error
	started           time.Time
	pollTime          time.Duration
	showHelp          bool
	poll              func() error
}

func New(cfg config.Config, store *storage.Store, nodeID string) Model {
	pollTime := time.Duration(cfg.Scheduler.PollIntervalSeconds) * time.Second
	if pollTime <= 0 {
		pollTime = time.Minute
	}
	return Model{cfg: cfg, store: store, nodeID: nodeID, started: time.Now(), pollTime: pollTime}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.refresh, tea.Tick(time.Second, func(time.Time) tea.Msg { return refreshMsg{} }))
}

func (m Model) refresh() tea.Msg {
	_ = m
	return refreshMsg{}
}

func (m Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "Q", "ctrl+c", "alt+x", "alt+q":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor+1 < len(m.queue) {
				m.cursor++
			}
		case "home", "g":
			m.cursor = 0
		case "end", "G":
			if len(m.queue) > 0 {
				m.cursor = len(m.queue) - 1
			}
		case "pgup":
			m.cursor -= 10
			if m.cursor < 0 {
				m.cursor = 0
			}
		case "pgdown":
			m.cursor += 10
			if m.cursor >= len(m.queue) {
				m.cursor = len(m.queue) - 1
			}
		case "f1", "?", "h", "H":
			m.showHelp = !m.showHelp
		case "r", "R", "ctrl+r":
			return m, func() tea.Msg { return refreshMsg{} }
		case "p", "P", "alt+p", "ctrl+p":
			if m.poll != nil {
				poll := m.poll
				return m, func() tea.Msg {
					return pollResultMsg{err: poll()}
				}
			}
		}
	case pollResultMsg:
		m.err = msg.err
	case refreshMsg:
		queue, err := m.store.ListQueue(context.Background(), "all", "all")
		if err != nil {
			m.err = err
		} else {
			m.queue = queue
			m.err = nil
		}
		spool, err := storage.ListSpoolFiles(m.cfg.Storage.Spool)
		if err != nil {
			m.err = err
		} else {
			m.spool = spool
			registeredPaths := make(map[string]struct{}, len(m.queue))
			for _, transfer := range m.queue {
				registeredPaths[transfer.StagedPath] = struct{}{}
			}
			m.unregisteredSpool = 0
			for _, file := range m.spool {
				if _, registered := registeredPaths[file.Path]; !registered {
					m.unregisteredSpool++
				}
			}
		}
		stats, err := m.store.QueueStats(context.Background())
		if err != nil {
			m.err = err
		} else {
			m.stats = stats
		}
		if m.cursor >= len(m.queue) {
			m.cursor = len(m.queue) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		return m, tea.Tick(time.Second, func(time.Time) tea.Msg { return refreshMsg{} })
	}
	return m, nil
}

func (m *Model) SetPollFunc(poll func() error) {
	m.poll = poll
}

func (m Model) View() string {
	var b strings.Builder
	fmt.Fprintln(&b, "NodeMail live")
	fmt.Fprintf(&b, "Node: %s  Listen: %s  Running: %s\n",
		m.nodeID, m.cfg.Listen, time.Since(m.started).Round(time.Second))
	fmt.Fprintf(&b, "UP: %s  DL: %s  Pending: %d/%d  In progress: %d\n",
		humanize.Bytes(uint64(m.stats.UploadedBytes)),
		humanize.Bytes(uint64(m.stats.DownloadedBytes)),
		m.stats.PendingOutgoing,
		m.stats.PendingIncoming,
		m.stats.InProgress)
	fmt.Fprintf(&b, "Spool: %d file(s)  Unregistered: %d\n", len(m.spool), m.unregisteredSpool)

	elapsedCycle := time.Since(m.started) % m.pollTime
	nextPoll := m.pollTime - elapsedCycle
	fmt.Fprintf(&b, "Next poll: %s  |  F1 Help  Alt-P Poll  Q Quit\n\n",
		nextPoll.Round(time.Second))
	if m.showHelp {
		fmt.Fprintln(&b, "Keys: Up/k Down/j Home/g End/G PgUp/PgDn R Refresh Alt-P Poll F1/? Help Q Quit")
		fmt.Fprintln(&b)
	}
	fmt.Fprintln(&b, "Queue")
	fmt.Fprintln(&b, "ID                                DIR        STATUS       PEER              FILE")
	for i, transfer := range m.queue {
		prefix := " "
		if i == m.cursor {
			prefix = ">"
		}
		name := transfer.FileName
		if len(name) > 18 {
			name = name[:15] + "..."
		}
		fmt.Fprintf(&b, "%s%s  %-9s  %-11s  %-16s  %s\n",
			prefix, transfer.ID, transfer.Direction, transfer.Status,
			transfer.PeerNodeID, name)
	}
	if m.cursor >= 0 && m.cursor < len(m.queue) {
		selected := m.queue[m.cursor]
		if selected.LastError != "" {
			fmt.Fprintf(&b, "\nSelected error: %s\n", selected.LastError)
		}
	}
	if m.err != nil {
		fmt.Fprintf(&b, "\nError: %v\n", m.err)
	}
	return b.String()
}
