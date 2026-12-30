package model

import "time"

type User struct {
	ID           int64
	Username     string
	FullName     string
	Role         string // admin, lurah, operator
	PasswordHash string
	IsActive     bool
	CreatedAt    time.Time
}

type Session struct {
	Token     string
	UserID    int64
	CSRFToken string
	ExpiresAt time.Time
}

type Settings struct {
	VillageName   string
	District      string
	Regency       string
	Province      string
	VillageCode   string
	Address       string
	PostalCode    string
	Phone         string
	Email         string
	HeadName      string
	HeadTitle     string
	HeadNIP       string
	SecretaryName    string
	SecretaryNIP     string
	LogoFilename     string
	NumberingMode    string // per_service_all, per_service_type, global, per_classification
	DefaultPaperSize string // A4, F5, F4
}

type Classification struct {
	ID          int64
	Code        string
	Name        string
	Description string
}

type Official struct {
	ID        int64
	Name      string
	Title     string
	NIP       string
	IsActive  bool
	SortOrder int
}

type CitizenField struct {
	ID        int64
	FieldKey  string
	Label     string
	FieldType string // text, number, date, select, textarea
	Options   string // comma-separated for select
	Required  bool
	IsSystem  bool
	SortOrder int
}

type Citizen struct {
	ID              int64
	NIK             string
	NoKK            string
	FullName        string
	Gender          string
	BirthPlace      string
	BirthDate       string
	Religion        string
	MaritalStatus   string
	Education       string
	Occupation      string
	BloodType       string
	Citizenship     string
	Address         string
	RT              string
	RW              string
	Hamlet          string
	FatherName      string
	MotherName      string
	ResidenceStatus string
	CustomData      map[string]string
	CreatedAt       string
	UpdatedAt       string
}

type TemplateFormField struct {
	Type        string   `json:"tipe"`
	Code        string   `json:"kode"`
	Name        string   `json:"nama"`
	Description string   `json:"deskripsi"`
	Required    bool     `json:"required"`
	Options     []string `json:"pilihan"`
	InputName   string   `json:"-"`
}

type LetterTemplate struct {
	ID                 int64
	Code               string
	Name               string
	Category           string
	ClassificationCode string
	NumberFormat       string
	Description        string
	Engine             string // docx, html
	Filename           string
	HTMLContent        string
	FormFields         []TemplateFormField
	HeaderMode         int
	Placeholders       []string
	IsActive           bool
	CreatedAt          string
	UpdatedAt          string
}

type IncomingLetter struct {
	ID            int64
	AgendaNumber  string
	LetterNumber  string
	LetterDate    string
	ReceivedDate  string
	Sender        string
	Subject       string
	Urgency       string // Biasa, Penting, Segera, Rahasia
	Status        string // Baru, Didisposisikan, Selesai, Diarsipkan
	Classification string
	Notes         string
	Attachment    string
	CreatedBy     int64
	CreatedAt     string
}

type Disposition struct {
	ID               int64
	IncomingLetterID int64
	AgendaNumber     string
	LetterNumber     string
	LetterSubject    string
	Sender           string
	FromUser         string
	ToRecipient      string
	Instruction      string
	Deadline         string
	Status           string // Menunggu, Diproses, Selesai
	Notes            string
	CreatedAt        string
}

type OutgoingLetter struct {
	ID             int64
	LetterNumber   string
	LetterDate     string
	Recipient      string
	Subject        string
	Classification string
	Status         string // Draft, Diterbitkan, Diarsipkan
	Notes          string
	Attachment     string
	TemplateID     int64
	CitizenID      int64
	CitizenName    string
	CreatedBy      int64
	CreatedAt      string
}

type LetterHistory struct {
	ID           int64
	TemplateID   int64
	TemplateName string
	CitizenID    int64
	CitizenName  string
	CitizenNIK   string
	LetterNumber string
	OutputType   string // docx, html
	Filename     string
	RenderedHTML string
	CreatedBy    int64
	CreatorName  string
	CreatedAt    string
}

type DashboardStats struct {
	IncomingTotal     int
	IncomingPending   int
	OutgoingTotal     int
	DispositionActive int
	CitizenTotal      int
	TemplateActive    int
	GeneratedTotal    int
}

type MonthlyPoint struct {
	Label    string
	Incoming int
	Outgoing int
	InPct    int
	OutPct   int
}
