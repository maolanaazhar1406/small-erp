package model

import "time"

// ---------- Organization ----------

type Department struct {
	ID         int       `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	ParentID   *int      `json:"parent_id,omitempty"`
	ParentName string    `json:"parent_name,omitempty"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type DepartmentRequest struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"`
	IsActive *bool  `json:"is_active,omitempty"`
}

type Job struct {
	ID        int       `json:"id"`
	Title     string    `json:"title"`
	JobLevel  int       `json:"job_level"`
	Grade     string    `json:"grade"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type JobRequest struct {
	Title    string `json:"title"`
	JobLevel int    `json:"job_level"`
	Grade    string `json:"grade"`
	IsActive *bool  `json:"is_active,omitempty"`
}

type Location struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Address   string    `json:"address"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type LocationRequest struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	IsActive *bool  `json:"is_active,omitempty"`
}

type Shift struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	StartTime     string    `json:"start_time"`
	EndTime       string    `json:"end_time"`
	CrossMidnight bool      `json:"cross_midnight"`
	BreakMinutes  int       `json:"break_minutes"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ShiftRequest struct {
	Name          string `json:"name"`
	StartTime     string `json:"start_time"`
	EndTime       string `json:"end_time"`
	CrossMidnight bool   `json:"cross_midnight"`
	BreakMinutes  int    `json:"break_minutes"`
	IsActive      *bool  `json:"is_active,omitempty"`
}

// ---------- Workers & assignments ----------

type Worker struct {
	ID              int       `json:"id"`
	UserID          *int      `json:"user_id,omitempty"`
	WorkerNo        string    `json:"worker_no"`
	FullName        string    `json:"full_name"`
	NIK             string    `json:"nik"`
	NPWP            string    `json:"npwp"`
	TaxStatus       string    `json:"tax_status"`
	Contact         string    `json:"contact"`
	Address         string    `json:"address"`
	BankName        string    `json:"bank_name"`
	BankAccount     string    `json:"bank_account"`
	BankAccountName string    `json:"bank_account_name"`
	JoinDate        string    `json:"join_date"`
	ExitDate        *string   `json:"exit_date,omitempty"`
	Status          string    `json:"status"`
	DepartmentName  string    `json:"department_name,omitempty"`
	JobTitle        string    `json:"job_title,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type WorkerRequest struct {
	UserID          *int   `json:"user_id"`
	WorkerNo        string `json:"worker_no"`
	FullName        string `json:"full_name"`
	NIK             string `json:"nik"`
	NPWP            string `json:"npwp"`
	TaxStatus       string `json:"tax_status"`
	Contact         string `json:"contact"`
	Address         string `json:"address"`
	BankName        string `json:"bank_name"`
	BankAccount     string `json:"bank_account"`
	BankAccountName string `json:"bank_account_name"`
	JoinDate        string `json:"join_date"`
	ExitDate        string `json:"exit_date"`
	Status          string `json:"status"`
	DepartmentID    *int   `json:"department_id"`
	JobID           *int   `json:"job_id"`
	LocationID      *int   `json:"location_id"`
	ManagerID       *int   `json:"manager_id"`
	EmploymentType  string `json:"employment_type"`
}

type Assignment struct {
	ID             int       `json:"id"`
	WorkerID       int       `json:"worker_id"`
	DepartmentID   *int      `json:"department_id,omitempty"`
	DepartmentName string    `json:"department_name,omitempty"`
	JobID          *int      `json:"job_id,omitempty"`
	JobTitle       string    `json:"job_title,omitempty"`
	ManagerID      *int      `json:"manager_id,omitempty"`
	ManagerName    string    `json:"manager_name,omitempty"`
	LocationID     *int      `json:"location_id,omitempty"`
	LocationName   string    `json:"location_name,omitempty"`
	EmploymentType string    `json:"employment_type"`
	StartDate      string    `json:"start_date"`
	EndDate        *string   `json:"end_date,omitempty"`
	IsPrimary      bool      `json:"is_primary"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type CreateAssignmentRequest struct {
	DepartmentID   *int   `json:"department_id"`
	JobID          *int   `json:"job_id"`
	ManagerID      *int   `json:"manager_id"`
	LocationID     *int   `json:"location_id"`
	EmploymentType string `json:"employment_type"`
	StartDate      string `json:"start_date"`
	EndDate        string `json:"end_date"`
	IsPrimary      *bool  `json:"is_primary,omitempty"`
}

// ---------- ESS ----------

type ESSProfile struct {
	Worker     Worker        `json:"worker"`
	Assignment *Assignment   `json:"assignment,omitempty"`
	Company    CompanyAccess `json:"company"`
	Email      string        `json:"email,omitempty"`
	Username   string        `json:"username,omitempty"`
	Onboarding string        `json:"employment_type,omitempty"`
}

type ESSProfileUpdateRequest struct {
	Contact         string `json:"contact"`
	Address         string `json:"address"`
	BankName        string `json:"bank_name"`
	BankAccount     string `json:"bank_account"`
	BankAccountName string `json:"bank_account_name"`
}

// ---------- Attendance ----------

type RawTimeEvent struct {
	ID         int       `json:"id"`
	WorkerID   int       `json:"worker_id"`
	WorkerNo   string    `json:"worker_no,omitempty"`
	WorkerName string    `json:"worker_name,omitempty"`
	EventType  string    `json:"event_type"`
	EventTime  time.Time `json:"event_time"`
	Source     string    `json:"source"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

type ClockRequest struct {
	Note string `json:"note"`
}

type ClockResult struct {
	Event     RawTimeEvent `json:"event"`
	Timesheet *Timesheet   `json:"timesheet"`
	Message   string       `json:"message,omitempty"`
}

type Timesheet struct {
	ID              int        `json:"id"`
	WorkerID        int        `json:"worker_id"`
	WorkerNo        string     `json:"worker_no,omitempty"`
	WorkerName      string     `json:"worker_name,omitempty"`
	WorkDate        string     `json:"work_date"`
	ClockIn         *time.Time `json:"clock_in,omitempty"`
	ClockOut        *time.Time `json:"clock_out,omitempty"`
	WorkedMinutes   int        `json:"worked_minutes"`
	LateMinutes     int        `json:"late_minutes"`
	OvertimeMinutes int        `json:"overtime_minutes"`
	Status          string     `json:"status"`
	FinalizedAt     *time.Time `json:"finalized_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// ---------- Leave ----------

type LeaveType struct {
	ID                 int       `json:"id"`
	Code               string    `json:"code"`
	Name               string    `json:"name"`
	IsPaid             bool      `json:"is_paid"`
	RequiresAttachment bool      `json:"requires_attachment"`
	IsActive           bool      `json:"is_active"`
	AccrualAmount      float64   `json:"accrual_amount"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type LeaveTypeRequest struct {
	Code               string  `json:"code"`
	Name               string  `json:"name"`
	IsPaid             *bool   `json:"is_paid,omitempty"`
	RequiresAttachment bool    `json:"requires_attachment"`
	IsActive           *bool   `json:"is_active,omitempty"`
	AccrualAmount      float64 `json:"accrual_amount"`
}

type LeaveBalance struct {
	LeaveTypeID int     `json:"leave_type_id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	IsPaid      bool    `json:"is_paid"`
	Accrued     float64 `json:"accrued"`
	Taken       float64 `json:"taken"`
	Adjusted    float64 `json:"adjusted"`
	Balance     float64 `json:"balance"`
}

type LeaveRequest struct {
	ID              int        `json:"id"`
	WorkerID        int        `json:"worker_id"`
	WorkerNo        string     `json:"worker_no,omitempty"`
	WorkerName      string     `json:"worker_name,omitempty"`
	LeaveTypeID     int        `json:"leave_type_id"`
	LeaveTypeCode   string     `json:"leave_type_code,omitempty"`
	LeaveTypeName   string     `json:"leave_type_name,omitempty"`
	StartDate       string     `json:"start_date"`
	EndDate         string     `json:"end_date"`
	Days            float64    `json:"days"`
	HalfDay         bool       `json:"half_day"`
	Reason          string     `json:"reason"`
	Status          string     `json:"status"`
	ApprovedBy      *int       `json:"approved_by,omitempty"`
	ApprovedByName  string     `json:"approved_by_name,omitempty"`
	ApprovedAt      *time.Time `json:"approved_at,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type CreateLeaveRequest struct {
	LeaveTypeID int     `json:"leave_type_id"`
	StartDate   string  `json:"start_date"`
	EndDate     string  `json:"end_date"`
	HalfDay     bool    `json:"half_day"`
	Reason      string  `json:"reason"`
	WorkerID    int     `json:"worker_id,omitempty"` // hanya untuk admin
	Days        float64 `json:"days,omitempty"`      // opsional override
}

type LeaveDecisionRequest struct {
	Reason string `json:"reason"`
}

// ---------- Payroll ----------

type PayComponent struct {
	ID              int       `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	ComponentType   string    `json:"component_type"`
	CalculationType string    `json:"calculation_type"`
	Amount          float64   `json:"amount"`
	Percentage      float64   `json:"percentage"`
	Taxable         bool      `json:"taxable"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type PayComponentRequest struct {
	Code            string  `json:"code"`
	Name            string  `json:"name"`
	ComponentType   string  `json:"component_type"`
	CalculationType string  `json:"calculation_type"`
	Amount          float64 `json:"amount"`
	Percentage      float64 `json:"percentage"`
	Taxable         *bool   `json:"taxable,omitempty"`
	IsActive        *bool   `json:"is_active,omitempty"`
}

type Compensation struct {
	ID            int       `json:"id"`
	WorkerID      int       `json:"worker_id"`
	WorkerNo      string    `json:"worker_no,omitempty"`
	WorkerName    string    `json:"worker_name,omitempty"`
	ComponentID   int       `json:"component_id"`
	ComponentCode string    `json:"component_code,omitempty"`
	ComponentName string    `json:"component_name,omitempty"`
	Amount        float64   `json:"amount"`
	EffectiveFrom string    `json:"effective_from"`
	EffectiveTo   *string   `json:"effective_to,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type CompensationRequest struct {
	WorkerID      int     `json:"worker_id"`
	ComponentID   int     `json:"component_id"`
	Amount        float64 `json:"amount"`
	EffectiveFrom string  `json:"effective_from"`
	EffectiveTo   string  `json:"effective_to"`
}

type PayrollSettings struct {
	ID                        int                `json:"id"`
	EffectiveFrom             string             `json:"effective_from"`
	EffectiveTo               *string            `json:"effective_to,omitempty"`
	PTKPAmounts               map[string]float64 `json:"ptkp_amounts"`
	BpjsKesehatanEmployeeRate float64            `json:"bpjs_kesehatan_employee_rate"`
	BpjsKesehatanEmployerRate float64            `json:"bpjs_kesehatan_employer_rate"`
	BpjsKesehatanSalaryCap    float64            `json:"bpjs_kesehatan_salary_cap"`
	BpjsJHTEmployeeRate       float64            `json:"bpjs_jht_employee_rate"`
	BpjsJHTEmployerRate       float64            `json:"bpjs_jht_employer_rate"`
	BpjsJPEmployeeRate        float64            `json:"bpjs_jp_employee_rate"`
	BpjsJPEmployerRate        float64            `json:"bpjs_jp_employer_rate"`
	BpjsJPSalaryCap           float64            `json:"bpjs_jp_salary_cap"`
	BiayaJabatanRate          float64            `json:"biaya_jabatan_rate"`
	BiayaJabatanMaxAnnual     float64            `json:"biaya_jabatan_max_annual"`
	CreatedAt                 time.Time          `json:"created_at"`
}

type IncomeTaxBracket struct {
	BracketOrder int      `json:"bracket_order"`
	LowerBound   float64  `json:"lower_bound"`
	UpperBound   *float64 `json:"upper_bound,omitempty"`
	Rate         float64  `json:"rate"`
}

type PayrollRun struct {
	ID                    int           `json:"id"`
	Period                string        `json:"period"`
	Status                string        `json:"status"`
	TotalGross            float64       `json:"total_gross"`
	TotalDeductions       float64       `json:"total_deductions"`
	TotalTax              float64       `json:"total_tax"`
	TotalBpjsEmployee     float64       `json:"total_bpjs_employee"`
	TotalBpjsEmployer     float64       `json:"total_bpjs_employer"`
	TotalNet              float64       `json:"total_net"`
	CalculatedAt          *time.Time    `json:"calculated_at,omitempty"`
	ApprovedBy            *int          `json:"approved_by,omitempty"`
	ApprovedAt            *time.Time    `json:"approved_at,omitempty"`
	PaidAt                *time.Time    `json:"paid_at,omitempty"`
	DisbursementReference string        `json:"disbursement_reference,omitempty"`
	CreatedBy             *int          `json:"created_by,omitempty"`
	CreatedAt             time.Time     `json:"created_at"`
	UpdatedAt             time.Time     `json:"updated_at"`
	ItemCount             int           `json:"item_count,omitempty"`
	Items                 []PayrollItem `json:"items,omitempty"`
}

type CreatePayrollRunRequest struct {
	Period string `json:"period"`
}

type PayrollItemComponent struct {
	ComponentCode string  `json:"component_code"`
	ComponentName string  `json:"component_name"`
	ComponentType string  `json:"component_type"`
	Amount        float64 `json:"amount"`
}

type PayrollItem struct {
	ID              int                    `json:"id"`
	PayrollRunID    int                    `json:"payroll_run_id"`
	WorkerID        int                    `json:"worker_id"`
	WorkerNo        string                 `json:"worker_no,omitempty"`
	WorkerName      string                 `json:"worker_name,omitempty"`
	Gross           float64                `json:"gross"`
	BpjsEmployee    float64                `json:"bpjs_employee"`
	BpjsEmployer    float64                `json:"bpjs_employer"`
	Tax             float64                `json:"tax"`
	TotalDeductions float64                `json:"total_deductions"`
	Net             float64                `json:"net"`
	BankName        string                 `json:"bank_name,omitempty"`
	BankAccount     string                 `json:"bank_account,omitempty"`
	BankAccountName string                 `json:"bank_account_name,omitempty"`
	Components      []PayrollItemComponent `json:"components,omitempty"`
}

type Payslip struct {
	ID            int                    `json:"id"`
	PayrollItemID int                    `json:"payroll_item_id"`
	PayslipNumber string                 `json:"payslip_number"`
	Period        string                 `json:"period,omitempty"`
	WorkerID      int                    `json:"worker_id,omitempty"`
	WorkerNo      string                 `json:"worker_no,omitempty"`
	WorkerName    string                 `json:"worker_name,omitempty"`
	Gross         float64                `json:"gross,omitempty"`
	Net           float64                `json:"net,omitempty"`
	PublishedAt   time.Time              `json:"published_at"`
	ViewedAt      *time.Time             `json:"viewed_at,omitempty"`
	Components    []PayrollItemComponent `json:"components,omitempty"`
}

type PayrollDisbursement struct {
	ID           int       `json:"id"`
	PayrollRunID int       `json:"payroll_run_id"`
	Filename     string    `json:"filename"`
	Format       string    `json:"format"`
	IsSimulated  bool      `json:"is_simulated"`
	Content      string    `json:"content,omitempty"`
	TotalAmount  float64   `json:"total_amount"`
	Warning      string    `json:"warning,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type OutboxEvent struct {
	EventID       string `json:"event_id"`
	EventType     string `json:"event_type"`
	AggregateType string `json:"aggregate_type"`
	AggregateID   int64  `json:"aggregate_id,omitempty"`
	SchemaVersion int    `json:"schema_version"`
	OccurredAt    string `json:"occurred_at"`
}

type Notification struct {
	ID               int       `json:"id"`
	Title            string    `json:"title"`
	Message          string    `json:"message"`
	NotificationType string    `json:"notification_type"`
	Link             string    `json:"link,omitempty"`
	IsRead           bool      `json:"is_read"`
	CreatedAt        time.Time `json:"created_at"`
}

type ESSSummary struct {
	Profile       ESSProfile     `json:"profile"`
	Today         *Timesheet     `json:"today,omitempty"`
	LeaveBalances []LeaveBalance `json:"leave_balances"`
	LatestPayslip *Payslip       `json:"latest_payslip,omitempty"`
	UnreadCount   int            `json:"unread_notifications"`
	Permissions   []string       `json:"permissions,omitempty"`
}
