// Package groundwire implements the Acrobits SMS Sender and Fetcher HTTP APIs.
package groundwire

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/1239t/vohive/internal/db"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

type Account struct {
	Username string `json:"username"`
	Token    string `json:"token"`
	DeviceID string `json:"device_id"`
	IMSI     string `json:"imsi"`
	Enabled  bool   `json:"enabled"`
}
type Config struct {
	PublicURL string    `json:"public_url"`
	Accounts  []Account `json:"accounts"`
}

// Prepare verifies that the bound SIM is present, then returns a sender which
// only submits to the modem. This service owns the outgoing history record.
type Prepare func(Account) (func(string, string) error, error)

type Job struct {
	Key         string `gorm:"primaryKey;size:64"`
	Account     string `gorm:"index:idx_gw_recent,priority:1"`
	Fingerprint string `gorm:"index:idx_gw_recent,priority:2"`
	State       string
	SMSID       uint
	CreatedAt   time.Time `gorm:"index:idx_gw_recent,priority:3"`
}

func (Job) TableName() string { return "groundwire_send_jobs" }

type limiter struct {
	bucket *rate.Limiter
	seen   time.Time
}
type Service struct {
	config    Config
	database  *gorm.DB
	prepare   Prepare
	mu        sync.Mutex
	ips       map[string]*limiter
	accounts  map[string]*rate.Limiter
	reserveMu sync.Mutex
}

func Load(path string) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return c, err
	}
	if st.Mode().Perm()&0077 != 0 {
		return c, errors.New("Groundwire config must have mode 0600")
	}
	err = json.NewDecoder(io.LimitReader(f, 65536)).Decode(&c)
	return c, err
}

var digits = regexp.MustCompile(`^[0-9]{5,20}$`)
var phoneRE = regexp.MustCompile(`^\+?[0-9]{3,20}$`)

func New(c Config, database *gorm.DB, prepare Prepare) (*Service, error) {
	u, err := url.Parse(c.PublicURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("Groundwire public_url must be an HTTPS origin")
	}
	seen := map[string]bool{}
	if len(c.Accounts) == 0 || len(c.Accounts) > 100 {
		return nil, errors.New("invalid Groundwire account count")
	}
	for _, a := range c.Accounts {
		if a.Username == "" || len(a.Username) > 64 || seen[a.Username] || len(a.Token) < 32 || len(a.Token) > 128 || strings.ContainsAny(a.Token, "\r\n\t ") || a.DeviceID == "" || !digits.MatchString(a.IMSI) {
			return nil, errors.New("invalid Groundwire account configuration")
		}
		seen[a.Username] = true
	}
	if database == nil || prepare == nil {
		return nil, errors.New("Groundwire database and sender are required")
	}
	if err := db.EnableSMSSync(database); err != nil {
		return nil, err
	}
	if err := database.AutoMigrate(&Job{}); err != nil {
		return nil, err
	}
	return &Service{config: c, database: database, prepare: prepare, ips: map[string]*limiter{}, accounts: map[string]*rate.Limiter{}}, nil
}

// Setup is returned only through the existing administrator authentication.
func (s *Service) Setup() []map[string]string {
	out := []map[string]string{}
	base := strings.TrimRight(s.config.PublicURL, "/") + "/api/groundwire/"
	for _, a := range s.config.Accounts {
		if !a.Enabled {
			continue
		}
		credentials := "username=" + url.QueryEscape(a.Username) + "&password=" + url.QueryEscape(a.Token)
		out = append(out, map[string]string{
			"username": a.Username, "device_id": a.DeviceID,
			"send_url": base + "send", "fetch_url": base + "fetch",
			"send_post":    credentials + "&sms_to=%sms_to%&sms_body=%sms_body%&content_type=%content_type%&disposition_notification=%disposition_notification%",
			"fetch_post":   credentials + "&last_id=%last_known_sms_id%&last_sent_id=%last_known_sent_sms_id%",
			"content_type": "application/x-www-form-urlencoded",
		})
	}
	return out
}

func (s *Service) allowIP(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for key, v := range s.ips {
		if now.Sub(v.seen) > 10*time.Minute {
			delete(s.ips, key)
		}
	}
	v := s.ips[ip]
	if v == nil {
		if len(s.ips) >= 4096 {
			return false
		}
		v = &limiter{bucket: rate.NewLimiter(5, 120)}
		s.ips[ip] = v
	}
	v.seen = now
	return v.bucket.Allow()
}
func (s *Service) allowSend(account string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.accounts[account]
	if l == nil {
		l = rate.NewLimiter(rate.Every(6*time.Second), 5)
		s.accounts[account] = l
	}
	return l.Allow()
}

type reply struct {
	XMLName     xml.Name `json:"-" xml:"response"`
	Error       int      `json:"error" xml:"error"`
	Message     string   `json:"message,omitempty" xml:"message,omitempty"`
	Description string   `json:"description" xml:"description"`
	SMSID       string   `json:"sms_id,omitempty" xml:"sms_id,omitempty"`
}

func respond(w http.ResponseWriter, code int, value any, asJSON bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if asJSON {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	}
	w.WriteHeader(code)
	if asJSON {
		_ = json.NewEncoder(w).Encode(value)
	} else {
		_ = xml.NewEncoder(w).Encode(value)
	}
}
func failure(w http.ResponseWriter, code int, message string, asJSON bool) {
	respond(w, code, reply{Error: code, Message: message, Description: message}, asJSON)
}
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	asJSON := strings.Contains(r.Header.Get("Accept"), "application/json")
	if r.TLS == nil {
		failure(w, 426, "请使用 HTTPS 短信接口", asJSON)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		failure(w, 405, "仅支持 POST", asJSON)
		return
	}
	if r.URL.RawQuery != "" {
		failure(w, 400, "参数必须放在 POST 内容中", asJSON)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !s.allowIP(ip) {
		failure(w, 429, "请求过于频繁", asJSON)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	form := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var body map[string]string
		decoder := json.NewDecoder(r.Body)
		if decoder.Decode(&body) != nil {
			failure(w, 400, "请求格式错误", asJSON)
			return
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			failure(w, 400, "请求格式错误", asJSON)
			return
		}
		for k, v := range body {
			form.Set(k, v)
		}
	} else {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			failure(w, 415, "请使用 POST 表单或 JSON", asJSON)
			return
		}
		if r.ParseForm() != nil {
			failure(w, 400, "请求格式错误", asJSON)
			return
		}
		form = r.PostForm
	}
	var account *Account
	provided := sha256.Sum256([]byte(form.Get("password")))
	for _, a := range s.config.Accounts {
		expected := sha256.Sum256([]byte(a.Token))
		if subtle.ConstantTimeCompare(provided[:], expected[:]) == 1 && a.Username == form.Get("username") && a.Enabled {
			copy := a
			account = &copy
		}
	}
	if account == nil {
		failure(w, 401, "短信账号或密钥错误", asJSON)
		return
	}
	switch r.URL.Path {
	case "/api/groundwire/send":
		s.send(w, *account, form, asJSON)
	case "/api/groundwire/fetch":
		s.fetch(w, *account, form, asJSON)
	default:
		failure(w, 404, "接口不存在", asJSON)
	}
}

func digest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}
func (s *Service) reserve(a Account, fingerprint, requestID string) (Job, bool, error) {
	s.reserveMu.Lock()
	defer s.reserveMu.Unlock()
	job := Job{}
	if requestID == "" {
		err := s.database.Where("account = ? AND fingerprint = ? AND created_at >= ?", a.Username, fingerprint, time.Now().Add(-time.Minute)).Order("created_at desc").First(&job).Error
		if err == nil {
			return job, false, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return job, false, err
		}
		requestID = fmt.Sprintf("fallback:%d", time.Now().UnixNano())
	}
	key := digest(a.Username, requestID)
	err := s.database.First(&job, "key = ?", key).Error
	if err == nil {
		return job, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return job, false, err
	}
	job = Job{Key: key, Account: a.Username, Fingerprint: fingerprint, State: "sending", CreatedAt: time.Now()}
	if err := s.database.Create(&job).Error; err != nil {
		return job, false, err
	}
	return job, true, nil
}
func (s *Service) send(w http.ResponseWriter, a Account, f url.Values, asJSON bool) {
	if f.Get("content_type") == deleteContentType || f.Get("content_type") == dispositionContentType {
		s.control(w, a, f, asJSON)
		return
	}
	phone := strings.TrimSpace(f.Get("sms_to"))
	body := f.Get("sms_body")
	ct := f.Get("content_type")
	if ct != "" && ct != "text/plain" {
		failure(w, 415, "当前不支持该消息类型或附件", asJSON)
		return
	}
	if !phoneRE.MatchString(phone) || strings.TrimSpace(body) == "" || !utf8.ValidString(body) || utf8.RuneCountInString(body) > 1000 || strings.ContainsAny(body, "\x00") {
		failure(w, 400, "号码或短信内容无效（最多 1000 字符）", asJSON)
		return
	}
	requestID := f.Get("request_id")
	if requestID == "" {
		requestID = strings.SplitN(f.Get("disposition_notification"), ":", 2)[0]
	}
	if len(requestID) > 256 || strings.Contains(requestID, "%") {
		failure(w, 400, "短信模板参数未正确展开", asJSON)
		return
	}
	if !s.allowSend(a.Username) {
		failure(w, 429, "发送过于频繁，请稍后再试", asJSON)
		return
	}
	fingerprint := digest(a.IMSI, phone, body)
	job, fresh, err := s.reserve(a, fingerprint, requestID)
	if err != nil {
		failure(w, 503, "无法保存发送请求，未发送短信", asJSON)
		return
	}
	if !fresh {
		if job.Fingerprint != fingerprint {
			failure(w, 409, "请求标识已用于其他短信", asJSON)
			return
		}
		s.jobReply(w, job, asJSON)
		return
	}
	sender, err := s.prepare(a)
	if err != nil {
		_ = s.database.Model(&job).Update("state", "unavailable").Error
		failure(w, 503, "绑定的 SIM 暂不可发送，请检查设备状态", asJSON)
		return
	}
	// Once submission starts, never retry a job automatically. A crash or modem
	// timeout can leave the actual network result unknown.
	sendErr := sender(phone, body)
	status := 2
	state := "submitted"
	if sendErr != nil {
		status = 3
		state = "unknown"
	}
	id, err := db.SaveSMSWithLocalPhoneID(a.IMSI, "", a.DeviceID, phone, body, 2, status, time.Now())
	if err != nil || id == 0 {
		failure(w, 503, "发送结果未完整保存，请先核对短信中心，勿直接重发", asJSON)
		return
	}
	if err = s.database.Model(&job).Updates(map[string]any{"state": state, "sms_id": id}).Error; err != nil {
		failure(w, 503, "发送结果未完整保存，请先核对短信中心，勿直接重发", asJSON)
		return
	}
	job.State = state
	job.SMSID = id
	s.jobReply(w, job, asJSON)
}
func (s *Service) jobReply(w http.ResponseWriter, j Job, asJSON bool) {
	if j.State == "submitted" {
		wireID, err := db.MessageSyncID(s.database, j.SMSID)
		if err != nil {
			failure(w, 503, "同步记录暂不可用，请勿重发", asJSON)
			return
		}
		respond(w, 200, reply{Description: "已提交短信，尚不代表对方收到", SMSID: strconv.FormatUint(uint64(wireID), 10)}, asJSON)
		return
	}
	if j.State == "unavailable" {
		failure(w, 503, "绑定的 SIM 暂不可发送，请检查设备状态", asJSON)
		return
	}
	failure(w, 409, "该请求正在处理或发送结果不确定，请先核对短信中心，勿直接重发", asJSON)
}

type Message struct {
	Disposition string `json:"disposition_notification,omitempty" xml:"disposition_notification,omitempty"`
	ID          string `json:"sms_id" xml:"sms_id"`
	Date        string `json:"sending_date" xml:"sending_date"`
	Sender      string `json:"sender,omitempty" xml:"sender,omitempty"`
	Recipient   string `json:"recipient,omitempty" xml:"recipient,omitempty"`
	Text        string `json:"sms_text" xml:"sms_text"`
	ContentType string `json:"content_type" xml:"content_type"`
	Displayed   bool   `json:"displayed,omitempty" xml:"displayed,omitempty"`
}
type history struct {
	XMLName  xml.Name  `json:"-" xml:"response"`
	Date     string    `json:"date" xml:"date"`
	Received []Message `json:"received_smss" xml:"received_smss>item"`
	Sent     []Message `json:"sent_smss" xml:"sent_smss>item"`
}
type legacyHistory struct {
	XMLName xml.Name  `json:"-" xml:"response"`
	Date    string    `json:"date" xml:"date"`
	Unread  []Message `json:"unread_smss" xml:"unread_smss>item"`
	Read    []Message `json:"read_smss" xml:"read_smss>item"`
	Sent    []Message `json:"sent_smss" xml:"sent_smss>item"`
}

func cursor(v string) (uint64, error) {
	if v == "" {
		return 0, nil
	}
	return strconv.ParseUint(v, 10, 63)
}
