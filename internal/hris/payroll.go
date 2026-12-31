package hris

import (
	"math"
	"strings"
)

// PayrollEarning is one earning component snapshot for calculation.
type PayrollEarning struct {
	Code    string  `json:"code"`
	Name    string  `json:"name"`
	Amount  float64 `json:"amount"`
	Taxable bool    `json:"taxable"`
}

// PayrollCalcInput contains all configurable inputs for one worker in a period.
type PayrollCalcInput struct {
	TaxStatus string
	Earnings  []PayrollEarning
	Settings  PayrollSettingsConfig
	Brackets  []TaxBracket
}

type PayrollSettingsConfig struct {
	PTKPAmounts           map[string]float64
	KesehatanEmployeeRate float64
	KesehatanEmployerRate float64
	KesehatanSalaryCap    float64
	JHTEmployeeRate       float64
	JHTEmployerRate       float64
	JPEmployeeRate        float64
	JPEmployerRate        float64
	JPSalaryCap           float64
	BiayaJabatanRate      float64
	BiayaJabatanMaxAnnual float64
}

type TaxBracket struct {
	LowerBound float64
	UpperBound *float64
	Rate       float64
}

type PayrollCalcResult struct {
	Gross             float64
	TaxableGross      float64
	BpjsKesehatanEmp  float64
	BpjsKesehatanEr   float64
	BpjsJHTEmp        float64
	BpjsJHTEr         float64
	BpjsJPEmp         float64
	BpjsJPEr          float64
	BpjsEmployeeTotal float64
	BpjsEmployerTotal float64
	BiayaJabatan      float64
	PTKP              float64
	PKP               float64
	TaxAnnual         float64
	Tax               float64
	TotalDeductions   float64
	Net               float64
	EarningBreakdown  []PayrollEarning
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// CalculatePayroll menghitung payroll bulanan MVP mengikuti ketentuan umum
// Indonesia: BPJS Kesehatan/JHT/JP karyawan & employer, biaya jabatan 5%
// (maksimum tahunan), PTKP berdasarkan status, dan tarif progresif PPh 21
// UU HPP atas penghasilan neto disetahunkan. Parameter berasal dari konfigurasi
// berversi (bukan hardcode di perhitungan).
func CalculatePayroll(in PayrollCalcInput) PayrollCalcResult {
	res := PayrollCalcResult{}
	for _, e := range in.Earnings {
		if e.Amount <= 0 {
			continue
		}
		res.Gross += e.Amount
		if e.Taxable {
			res.TaxableGross += e.Amount
		}
		res.EarningBreakdown = append(res.EarningBreakdown, e)
	}
	res.Gross = round2(res.Gross)

	s := in.Settings
	kesehatanBase := math.Min(res.Gross, s.KesehatanSalaryCap)
	if s.KesehatanSalaryCap <= 0 {
		kesehatanBase = res.Gross
	}
	res.BpjsKesehatanEmp = round2(kesehatanBase * s.KesehatanEmployeeRate)
	res.BpjsKesehatanEr = round2(kesehatanBase * s.KesehatanEmployerRate)

	res.BpjsJHTEmp = round2(res.Gross * s.JHTEmployeeRate)
	res.BpjsJHTEr = round2(res.Gross * s.JHTEmployerRate)

	jpBase := math.Min(res.Gross, s.JPSalaryCap)
	if s.JPSalaryCap <= 0 {
		jpBase = res.Gross
	}
	res.BpjsJPEmp = round2(jpBase * s.JPEmployeeRate)
	res.BpjsJPEr = round2(jpBase * s.JPEmployerRate)

	res.BpjsEmployeeTotal = round2(res.BpjsKesehatanEmp + res.BpjsJHTEmp + res.BpjsJPEmp)
	res.BpjsEmployerTotal = round2(res.BpjsKesehatanEr + res.BpjsJHTEr + res.BpjsJPEr)

	// Biaya jabatan bulanan = 5% gross, maksimum bulanan = max tahunan / 12.
	bjMonthly := res.Gross * s.BiayaJabatanRate
	if s.BiayaJabatanMaxAnnual > 0 {
		maxMonthly := s.BiayaJabatanMaxAnnual / 12
		if bjMonthly > maxMonthly {
			bjMonthly = maxMonthly
		}
	}
	res.BiayaJabatan = round2(bjMonthly)

	// BPJS Kesehatan karyawan tidak mengurangi penghasilan bruto;
	// iuran JHT dan JP karyawan bersifat deductible.
	netMonthly := res.TaxableGross - res.BiayaJabatan - res.BpjsJHTEmp - res.BpjsJPEmp
	if netMonthly < 0 {
		netMonthly = 0
	}
	annualNet := netMonthly * 12

	status := strings.ToUpper(strings.TrimSpace(in.TaxStatus))
	if status == "" {
		status = "TK/0"
	}
	ptkp, ok := s.PTKPAmounts[status]
	if !ok {
		ptkp = s.PTKPAmounts["TK/0"]
	}
	if ptkp == 0 {
		ptkp = 54000000
	}
	res.PTKP = ptkp

	pkp := annualNet - ptkp
	if pkp < 0 {
		pkp = 0
	}
	// Pembulatan PKP ke ribuan penuh ke bawah.
	pkp = math.Floor(pkp/1000) * 1000
	res.PKP = pkp

	taxAnnual := 0.0
	for _, b := range in.Brackets {
		if pkp <= b.LowerBound {
			continue
		}
		upper := pkp
		if b.UpperBound != nil && upper > *b.UpperBound {
			upper = *b.UpperBound
		}
		slice := upper - b.LowerBound
		if slice > 0 {
			taxAnnual += slice * b.Rate
		}
	}
	res.TaxAnnual = round2(taxAnnual)
	res.Tax = round2(taxAnnual / 12)
	res.TotalDeductions = round2(res.BpjsEmployeeTotal + res.Tax)
	res.Net = round2(res.Gross - res.TotalDeductions)
	return res
}
