// friends-chat server
//
// A tiny chat backend in pure Go (standard library only — no external
// dependencies, so it compiles to a single binary that runs anywhere:
// Termux, a $5 VPS, a Raspberry Pi...).
//
// Features:
//   - username + password accounts (PBKDF2-hashed passwords)
//   - direct (1-to-1) conversations, found or created by username
//   - messages stored in a single JSON file next to the binary
//   - clients poll for new messages (simple and reliable over HTTP)
//
// Configuration (environment variables):
//   PORT          port to listen on            (default 8080)
//   DATA_FILE     where to store the data      (default chat_data.json
//                 next to the binary)
//
// Run:  PORT=8080 ./friends-chat-server
// Test: curl http://localhost:8080/api/health
package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ------------------------------------------------------------
// Data model
// ------------------------------------------------------------

type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"` // lowercase
	DisplayName  string `json:"display_name"`
	PasswordHash string `json:"password_hash"`
	CreatedAt    int64  `json:"created_at_ms"`
}

type Conversation struct {
	ID      string   `json:"id"`
	IsGroup bool     `json:"is_group"`
	Name    string   `json:"name"` // group chats only
	Members []string `json:"members"`
}

type Message struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id"`
	SenderID       string `json:"sender_id"`
	Content        string `json:"content"`
	CreatedAt      int64  `json:"created_at_ms"` // unix milliseconds
}

// DB is the whole database, persisted as one JSON file. For a friends-only
// chat this is deliberately simple: load all, mutate, save.
type DB struct {
	Users         map[string]*User           `json:"users"`          // id -> user
	ByUsername    map[string]string          `json:"by_username"`    // username -> id
	Conversations map[string]*Conversation   `json:"conversations"`  // id -> conversation
	Messages      map[string][]*Message      `json:"messages"`       // conversation id -> messages
	Tokens        map[string]string          `json:"tokens"`         // token -> user id
}

type Store struct {
	mu   sync.Mutex
	path string
	db   *DB
}

func NewStore(path string) *Store {
	s := &Store{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &s.db); err != nil {
			log.Fatalf("corrupt data file %s: %v", path, err)
		}
		log.Printf("loaded %s: %d users, %d conversations",
			path, len(s.db.Users), len(s.db.Conversations))
	} else {
		s.db = &DB{
			Users:         map[string]*User{},
			ByUsername:    map[string]string{},
			Conversations: map[string]*Conversation{},
			Messages:      map[string][]*Message{},
			Tokens:        map[string]string{},
		}
	}
	return s
}

// save persists the DB atomically (write temp file, then rename).
func (s *Store) save() {
	raw, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		log.Printf("marshal error: %v", err)
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		log.Printf("write error: %v", err)
		return
	}
	if err := os.Rename(tmp, s.path); err != nil {
		log.Printf("rename error: %v", err)
	}
}

func (s *Store) userByToken(token string) *User {
	if id, ok := s.db.Tokens[token]; ok {
		return s.db.Users[id]
	}
	return nil
}

func isMember(conv *Conversation, userID string) bool {
	for _, m := range conv.Members {
		if m == userID {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------
// Password hashing (PBKDF2-HMAC-SHA256, implemented with stdlib only)
// ------------------------------------------------------------

const pbkdf2Iterations = 60000 // fine for a private app; cheap for CPUs

func pbkdf2Key(password string, salt []byte, iter, keyLen int) []byte {
	mac := func(data []byte) []byte {
		h := hmac.New(sha256.New, []byte(password))
		h.Write(data)
		return h.Sum(nil)
	}
	blocks := (keyLen + 31) / 32
	var dk []byte
	counter := make([]byte, 4)
	for block := 1; block <= blocks; block++ {
		binary.BigEndian.PutUint32(counter, uint32(block))
		u := mac(append(append([]byte{}, salt...), counter...))
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			u = mac(u)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic(err)
	}
	key := pbkdf2Key(password, salt, pbkdf2Iterations, 32)
	return fmt.Sprintf("%d:%s:%s",
		pbkdf2Iterations,
		base64.StdEncoding.EncodeToString(salt),
		base64.StdEncoding.EncodeToString(key))
}

func checkPassword(password, stored string) bool {
	parts := strings.Split(stored, ":")
	if len(parts) != 3 {
		return false
	}
	var iter int
	if _, err := fmt.Sscanf(parts[0], "%d", &iter); err != nil || iter < 1 {
		return false
	}
	salt, err1 := base64.StdEncoding.DecodeString(parts[1])
	want, err2 := base64.StdEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil {
		return false
	}
	got := pbkdf2Key(password, salt, iter, len(want))
	// constant-time compare
	if len(got) != len(want) {
		return false
	}
	var diff byte
	for i := range got {
		diff |= got[i] ^ want[i]
	}
	return diff == 0
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// ------------------------------------------------------------
// HTTP helpers
// ------------------------------------------------------------

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, apiError{Error: msg})
}

// authUser extracts "Authorization: Bearer <token>" and resolves the user.
func (s *Store) authUser(r *http.Request) *User {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userByToken(strings.TrimPrefix(auth, "Bearer "))
}

func decodeBody(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(v)
}

// ------------------------------------------------------------
// Handlers
// ------------------------------------------------------------

var usernameRe = regexp.MustCompile(`^[a-z0-9_]{3,20}$`)

type credentials struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type authResponse struct {
	Token       string `json:"token"`
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

func (s *Store) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body credentials
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad JSON body")
		return
	}
	username := strings.ToLower(strings.TrimSpace(body.Username))
	if !usernameRe.MatchString(username) {
		writeErr(w, http.StatusBadRequest,
			"username must be 3-20 chars of a-z, 0-9, _")
		return
	}
	if len(body.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "password must be at least 6 characters")
		return
	}
	displayName := strings.TrimSpace(body.DisplayName)
	if displayName == "" {
		displayName = username
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.db.ByUsername[username]; exists {
		writeErr(w, http.StatusConflict, "that username is already taken")
		return
	}
	user := &User{
		ID:           randomToken()[:16],
		Username:     username,
		DisplayName:  displayName,
		PasswordHash: hashPassword(body.Password),
		CreatedAt:    time.Now().UnixMilli(),
	}
	s.db.Users[user.ID] = user
	s.db.ByUsername[username] = user.ID
	token := randomToken()
	s.db.Tokens[token] = user.ID
	s.save()
	writeJSON(w, http.StatusCreated, authResponse{
		Token: token, UserID: user.ID,
		Username: user.Username, DisplayName: user.DisplayName,
	})
}

func (s *Store) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body credentials
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad JSON body")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.db.ByUsername[strings.ToLower(strings.TrimSpace(body.Username))]
	if !ok {
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	user := s.db.Users[id]
	if !checkPassword(body.Password, user.PasswordHash) {
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	token := randomToken()
	s.db.Tokens[token] = user.ID
	s.save()
	writeJSON(w, http.StatusOK, authResponse{
		Token: token, UserID: user.ID,
		Username: user.Username, DisplayName: user.DisplayName,
	})
}

func (s *Store) handleLogout(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		s.mu.Lock()
		delete(s.db.Tokens, strings.TrimPrefix(auth, "Bearer "))
		s.save()
		s.mu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Store) handleMe(w http.ResponseWriter, r *http.Request) {
	user := s.authUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "not signed in")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"user_id":      user.ID,
		"username":     user.Username,
		"display_name": user.DisplayName,
	})
}

type conversationOut struct {
	ID               string `json:"id"`
	IsGroup          bool   `json:"is_group"`
	Title            string `json:"title"`
	OtherUserID      string `json:"other_user_id,omitempty"`
	OtherDisplayName string `json:"other_display_name,omitempty"`
	LastMessage      string `json:"last_message,omitempty"`
	LastMessageMs    int64  `json:"last_message_ms,omitempty"`
}

func (s *Store) handleConversations(w http.ResponseWriter, r *http.Request) {
	user := s.authUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "not signed in")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []conversationOut{}
	for _, conv := range s.db.Conversations {
		if !isMember(conv, user.ID) {
			continue
		}
		item := conversationOut{ID: conv.ID, IsGroup: conv.IsGroup, Title: conv.Name}
		// find the other member in direct chats
		for _, memberID := range conv.Members {
			if memberID == user.ID {
				continue
			}
			other := s.db.Users[memberID]
			if other != nil {
				item.OtherUserID = other.ID
				item.OtherDisplayName = other.DisplayName
				if !conv.IsGroup {
					item.Title = other.DisplayName
				}
			}
		}
		if msgs := s.db.Messages[conv.ID]; len(msgs) > 0 {
			last := msgs[len(msgs)-1]
			item.LastMessage = last.Content
			item.LastMessageMs = last.CreatedAt
		}
		out = append(out, item)
	}
	// newest conversation first
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].LastMessageMs > out[i].LastMessageMs {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type openChatRequest struct {
	Username string `json:"username"`
}

type openChatResponse struct {
	ID string `json:"id"`
}

// handleOpenChat finds or creates a direct conversation with another user.
func (s *Store) handleOpenChat(w http.ResponseWriter, r *http.Request) {
	user := s.authUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "not signed in")
		return
	}
	var body openChatRequest
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad JSON body")
		return
	}
	otherName := strings.ToLower(strings.TrimSpace(body.Username))

	s.mu.Lock()
	defer s.mu.Unlock()
	if otherName == user.Username {
		writeErr(w, http.StatusBadRequest, "you cannot chat with yourself")
		return
	}
	otherID, ok := s.db.ByUsername[otherName]
	if !ok {
		writeErr(w, http.StatusNotFound, "no user found with that username")
		return
	}

	// reuse an existing direct chat between the two users
	for _, conv := range s.db.Conversations {
		if conv.IsGroup || len(conv.Members) != 2 {
			continue
		}
		if isMember(conv, user.ID) && isMember(conv, otherID) {
			writeJSON(w, http.StatusOK, openChatResponse{ID: conv.ID})
			return
		}
	}

	conv := &Conversation{
		ID:      randomToken()[:16],
		IsGroup: false,
		Members: []string{user.ID, otherID},
	}
	s.db.Conversations[conv.ID] = conv
	s.save()
	writeJSON(w, http.StatusOK, openChatResponse{ID: conv.ID})
}

func (s *Store) handleMessages(w http.ResponseWriter, r *http.Request) {
	user := s.authUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "not signed in")
		return
	}
	convID := r.URL.Query().Get("conversation_id")
	afterMs, _ := parseInt64(r.URL.Query().Get("after"))

	s.mu.Lock()
	defer s.mu.Unlock()
	conv, ok := s.db.Conversations[convID]
	if !ok || !isMember(conv, user.ID) {
		writeErr(w, http.StatusForbidden, "not a member of that conversation")
		return
	}
	msgs := s.db.Messages[convID]
	if msgs == nil {
		msgs = []*Message{}
	}
	// return the messages after `after` (or the last 200)
	if afterMs > 0 {
		start := 0
		for start < len(msgs) && msgs[start].CreatedAt <= afterMs {
			start++
		}
		msgs = msgs[start:]
	} else if len(msgs) > 200 {
		msgs = msgs[len(msgs)-200:]
	}
	writeJSON(w, http.StatusOK, msgs)
}

type sendRequest struct {
	ConversationID string `json:"conversation_id"`
	Content        string `json:"content"`
}

func (s *Store) handleSend(w http.ResponseWriter, r *http.Request) {
	user := s.authUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "not signed in")
		return
	}
	var body sendRequest
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad JSON body")
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" || len(content) > 4000 {
		writeErr(w, http.StatusBadRequest, "message must be 1-4000 characters")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	conv, ok := s.db.Conversations[body.ConversationID]
	if !ok || !isMember(conv, user.ID) {
		writeErr(w, http.StatusForbidden, "not a member of that conversation")
		return
	}
	msg := &Message{
		ID:             randomToken()[:16],
		ConversationID: conv.ID,
		SenderID:       user.ID,
		Content:        content,
		CreatedAt:      time.Now().UnixMilli(),
	}
	s.db.Messages[conv.ID] = append(s.db.Messages[conv.ID], msg)
	s.save()
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Store) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, msgs := range s.db.Messages {
		total += len(msgs)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"service":    "friends-chat",
		"users":      len(s.db.Users),
		"messages":   total,
	})
}

// statusPage is shown at / so you can check the server from a browser.
func statusPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><html><head><title>friends-chat</title></head>
<body style="font-family:sans-serif;text-align:center;margin-top:60px">
<h1>friends-chat server is running</h1>
<p>Clients connect here. API is at <code>/api/*</code>.</p>
</body></html>`)
}

func parseInt64(s string) (int64, error) {
	var v int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not a number")
		}
		v = v*10 + int64(c-'0')
	}
	return v, nil
}

// ------------------------------------------------------------
// main
// ------------------------------------------------------------

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dataFile := os.Getenv("DATA_FILE")
	if dataFile == "" {
		dataFile = filepath.Join(".", "chat_data.json")
	}
	store := NewStore(dataFile)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", statusPage)
	mux.HandleFunc("GET /api/health", store.handleHealth)
	mux.HandleFunc("POST /api/register", store.handleRegister)
	mux.HandleFunc("POST /api/login", store.handleLogin)
	mux.HandleFunc("POST /api/logout", store.handleLogout)
	mux.HandleFunc("GET /api/me", store.handleMe)
	mux.HandleFunc("GET /api/conversations", store.handleConversations)
	mux.HandleFunc("POST /api/conversations", store.handleOpenChat)
	mux.HandleFunc("GET /api/messages", store.handleMessages)
	mux.HandleFunc("POST /api/messages", store.handleSend)

	addr := ":" + port
	log.Printf("friends-chat listening on %s (data: %s)", addr, dataFile)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
