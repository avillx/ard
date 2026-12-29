package files

import (
	"ard/internal/profile"
	"ard/internal/session"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	SessionsDir = "sessions"
)

var _ session.SessionsRepo = (*SessionFiles)(nil)

type SessionFiles struct {
	storage *Storage
}

func NewSessionFiles(storage *Storage) *SessionFiles {
	return &SessionFiles{
		storage: storage,
	}
}

func (r *SessionFiles) Session(sessionID session.ID) (session.Session, error) {
	// To prevent access by agent
	tryChmod(r.storage.Root(), SessionsDir, ModeARWX)
	defer tryChmod(r.storage.Root(), SessionsDir, ModeNoAccess)

	sessionFilePath := resolveSessionPath(sessionID)

	data, err := r.storage.Root().ReadFile(sessionFilePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, session.ErrSessionNotExist
		}
		return nil, err
	}

	return unmarshalSession(sessionID, data)
}

func (r *SessionFiles) Save(s session.Session) error {
	// To prevent access by agent
	tryChmod(r.storage.Root(), SessionsDir, ModeARWX)
	defer tryChmod(r.storage.Root(), SessionsDir, ModeNoAccess)

	data, err := marshalSession(s)
	if err != nil {
		return err
	}

	if err := r.storage.Root().MkdirAll(SessionsDir, ModeARWX); err != nil {
		return err
	}

	sessionFilePath := resolveSessionPath(s.ID())
	// the sessions dir is the access gate, the file itself stays owner-accessible
	return r.storage.Root().WriteFile(sessionFilePath, data, ModeARW)
}

func (r *SessionFiles) Delete(sessionID session.ID) error {
	// To prevent access by agent
	// Remove needs w and x on the dir, ModeARW has no x
	tryChmod(r.storage.Root(), SessionsDir, ModeARWX)
	defer tryChmod(r.storage.Root(), SessionsDir, ModeNoAccess)

	sessionFilePath := resolveSessionPath(sessionID)

	err := r.storage.Root().Remove(sessionFilePath)
	if errors.Is(err, fs.ErrNotExist) {
		return session.ErrSessionNotExist
	}

	return err
}

func (r *SessionFiles) Headers() ([]session.Header, error) {
	// To prevent access by agent
	tryChmod(r.storage.Root(), SessionsDir, ModeARX)
	defer tryChmod(r.storage.Root(), SessionsDir, ModeNoAccess)

	files, err := fs.ReadDir(r.storage.Root().FS(), SessionsDir)
	if err != nil {
		// if session folder does not exist, we return nil count of headers
		if errors.Is(err, fs.ErrNotExist) {
			return []session.Header{}, nil
		}
		return nil, err
	}

	var brokenHeaders []*session.BrokenHeaderError
	headers := []session.Header{}
	for _, file := range files {
		fileName := file.Name()
		rawID := strings.TrimSuffix(fileName, filepath.Ext(fileName))
		sessID := session.ID(rawID)

		pathToFile := filepath.Join(SessionsDir, fileName)
		f, err := r.storage.Root().OpenFile(pathToFile, os.O_RDONLY, 0)
		if err != nil {
			brokenHeader := session.NewBrokenHeaderError(sessID, err)
			brokenHeaders = append(brokenHeaders, brokenHeader)
			continue
		}

		// scan read only first line
		scanner := bufio.NewScanner(f)
		scanner.Scan()
		data := scanner.Bytes()
		if err := f.Close(); err != nil {
			brokenHeader := session.NewBrokenHeaderError(sessID, err)
			brokenHeaders = append(brokenHeaders, brokenHeader)
			continue
		}

		var header HeaderDTO
		dec := json.NewDecoder(bytes.NewReader(data))
		if err := dec.Decode(&header); err != nil {
			brokenHeader := session.NewBrokenHeaderError(sessID, err)
			brokenHeaders = append(brokenHeaders, brokenHeader)
			continue
		}

		headers = append(headers, session.NewHeader(
			sessID,
			header.InputTokens,
			header.OutputTokens,
			header.CreatedAt,
			header.UpdatedAt,
			header.ProfileID,
			header.Extras,
		))
	}

	if len(brokenHeaders) > 0 {
		err = session.NewBrokenHeadersError(brokenHeaders...)
	}

	return headers, err
}

type HeaderDTO struct {
	InputTokens  int64          `json:"input_tokens"`
	OutputTokens int64          `json:"output_tokens"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	ProfileID    profile.ID     `json:"profile_id"`
	Extras       map[string]any `json:"extras"`
}

func marshalSession(s session.Session) ([]byte, error) {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)

	if err := enc.Encode(HeaderDTO{
		InputTokens:  s.InputTokens(),
		OutputTokens: s.OutputTokens(),
		CreatedAt:    s.CreatedAt(),
		UpdatedAt:    s.UpdatedAt(),
		ProfileID:    s.ProfileID(),
		Extras:       s.Extras(),
	}); err != nil {
		return nil, err
	}

	for _, m := range messagesToDTO(s.Messages()) {
		if err := enc.Encode(m); err != nil {
			return nil, err
		}
	}

	return buf.Bytes(), nil
}

func unmarshalSession(sessionID session.ID, data []byte) (session.Session, error) {
	dec := json.NewDecoder(bytes.NewReader(data))

	var header HeaderDTO
	if err := dec.Decode(&header); err != nil {
		return nil, err
	}

	var msgs []MessageDTO
	for {
		var m MessageDTO
		err := dec.Decode(&m)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		msgs = append(msgs, m)
	}

	return dtoToSession(sessionID, header, msgs)
}

func dtoToSession(sessionID session.ID, headerDTO HeaderDTO, messagesDTO []MessageDTO) (session.Session, error) {
	msgs, err := messagesFromDTO(messagesDTO)
	if err != nil {
		return nil, err
	}
	return session.NewRestoredSession(
		session.NewHeader(
			sessionID,
			headerDTO.InputTokens,
			headerDTO.OutputTokens,
			headerDTO.CreatedAt,
			headerDTO.UpdatedAt,
			headerDTO.ProfileID,
			headerDTO.Extras,
		),
		msgs,
	), nil
}

func resolveSessionPath(sessionID session.ID) string {
	return filepath.Join(SessionsDir, fmt.Sprintf("%s.jsonl", sessionID))
}
