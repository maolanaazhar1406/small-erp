package model

import "time"

type Company struct {
	ID        int       `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	LegalName string    `json:"legal_name"`
	NPWP      string    `json:"npwp"`
	Address   string    `json:"address"`
	Phone     string    `json:"phone"`
	Email     string    `json:"email"`
	Timezone  string    `json:"timezone"`
	Currency  string    `json:"currency"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CompanyAccess struct {
	ID        int    `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	RoleID    int    `json:"role_id"`
	RoleName  string `json:"role_name"`
	IsDefault bool   `json:"is_default"`
}

type CreateCompanyRequest struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	LegalName string `json:"legal_name"`
	NPWP      string `json:"npwp"`
	Address   string `json:"address"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	Timezone  string `json:"timezone"`
	Currency  string `json:"currency"`
}

type UpdateCompanyRequest struct {
	Name      string `json:"name,omitempty"`
	LegalName string `json:"legal_name,omitempty"`
	NPWP      string `json:"npwp,omitempty"`
	Address   string `json:"address,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Email     string `json:"email,omitempty"`
	Timezone  string `json:"timezone,omitempty"`
	Currency  string `json:"currency,omitempty"`
	IsActive  *bool  `json:"is_active,omitempty"`
}

type AddCompanyMemberRequest struct {
	UserID    int  `json:"user_id"`
	RoleID    int  `json:"role_id"`
	IsDefault bool `json:"is_default"`
}

type SwitchCompanyRequest struct {
	CompanyID int `json:"company_id"`
}
