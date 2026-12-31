package hris

import (
	"math"
	"testing"
)

func defaultTestSettings() PayrollSettingsConfig {
	return PayrollSettingsConfig{
		PTKPAmounts: map[string]float64{
			"TK/0": 54000000, "TK/1": 58500000, "TK/2": 63000000, "TK/3": 67500000,
			"K/0": 58500000, "K/1": 63000000, "K/2": 67500000, "K/3": 72000000,
		},
		KesehatanEmployeeRate: 0.01,
		KesehatanEmployerRate: 0.04,
		KesehatanSalaryCap:    12000000,
		JHTEmployeeRate:       0.02,
		JHTEmployerRate:       0.037,
		JPEmployeeRate:        0.01,
		JPEmployerRate:        0.02,
		JPSalaryCap:           10547400,
		BiayaJabatanRate:      0.05,
		BiayaJabatanMaxAnnual: 6000000,
	}
}

func defaultTestBrackets() []TaxBracket {
	u1 := 250000000.0
	u2 := 500000000.0
	u3 := 5000000000.0
	return []TaxBracket{
		{LowerBound: 0, UpperBound: floatPtr(60000000), Rate: 0.05},
		{LowerBound: 60000000, UpperBound: &u1, Rate: 0.15},
		{LowerBound: 250000000, UpperBound: &u2, Rate: 0.25},
		{LowerBound: 500000000, UpperBound: &u3, Rate: 0.30},
		{LowerBound: 5000000000, UpperBound: nil, Rate: 0.35},
	}
}

func floatPtr(v float64) *float64 { return &v }

func assertMoney(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.001 {
		t.Errorf("%s: got %.2f, want %.2f", name, got, want)
	}
}

func TestCalculatePayrollGross10MillionTK0(t *testing.T) {
	res := CalculatePayroll(PayrollCalcInput{
		TaxStatus: "TK/0",
		Earnings:  []PayrollEarning{{Code: "BASIC", Name: "Gaji Pokok", Amount: 10000000, Taxable: true}},
		Settings:  defaultTestSettings(),
		Brackets:  defaultTestBrackets(),
	})
	assertMoney(t, "Gross", res.Gross, 10000000)
	assertMoney(t, "BPJS Kesehatan Employee", res.BpjsKesehatanEmp, 100000)
	assertMoney(t, "BPJS JHT Employee", res.BpjsJHTEmp, 200000)
	// Upah 10 juta di bawah cap JP (10.547.400), sehingga 1% dari upah.
	assertMoney(t, "BPJS JP Employee", res.BpjsJPEmp, 100000)
	assertMoney(t, "BPJS Employee Total", res.BpjsEmployeeTotal, 400000)
	assertMoney(t, "BPJS Employer Total", res.BpjsEmployerTotal, 400000+370000+200000)
	assertMoney(t, "Biaya Jabatan", res.BiayaJabatan, 500000)
	assertMoney(t, "PKP", res.PKP, 56400000)
	assertMoney(t, "Tax Annual", res.TaxAnnual, 2820000)
	assertMoney(t, "Tax Monthly", res.Tax, 235000)
	assertMoney(t, "Total Deductions", res.TotalDeductions, 635000)
	assertMoney(t, "Net", res.Net, 9365000)
}

func TestCalculatePayrollGross20MillionTK0(t *testing.T) {
	res := CalculatePayroll(PayrollCalcInput{
		TaxStatus: "TK/0",
		Earnings:  []PayrollEarning{{Code: "BASIC", Name: "Gaji Pokok", Amount: 20000000, Taxable: true}},
		Settings:  defaultTestSettings(),
		Brackets:  defaultTestBrackets(),
	})
	assertMoney(t, "BPJS Kesehatan Employee", res.BpjsKesehatanEmp, 120000)
	assertMoney(t, "BPJS JP Employee", res.BpjsJPEmp, 105474)
	assertMoney(t, "BPJS Employee Total", res.BpjsEmployeeTotal, 625474)
	assertMoney(t, "PKP", res.PKP, 173934000)
	assertMoney(t, "Tax Annual", res.TaxAnnual, 20090100)
	assertMoney(t, "Tax Monthly", res.Tax, 1674175)
	assertMoney(t, "Total Deductions", res.TotalDeductions, 2299649)
	assertMoney(t, "Net", res.Net, 17700351)
}

func TestCalculatePayrollNonTaxableEarningAndPTKPStatus(t *testing.T) {
	res := CalculatePayroll(PayrollCalcInput{
		TaxStatus: "K/3",
		Earnings: []PayrollEarning{
			{Code: "BASIC", Name: "Gaji Pokok", Amount: 4000000, Taxable: true},
			{Code: "TRANSPORT", Name: "Tunjangan Transport", Amount: 1000000, Taxable: false},
		},
		Settings: defaultTestSettings(),
		Brackets: defaultTestBrackets(),
	})
	assertMoney(t, "Gross includes non-taxable", res.Gross, 5000000)
	assertMoney(t, "Taxable Gross excludes non-taxable", res.TaxableGross, 4000000)
	assertMoney(t, "PTKP K/3", res.PTKP, 72000000)
	if res.PKP != 0 || res.Tax != 0 {
		t.Errorf("expected no tax under PTKP, got PKP=%.2f Tax=%.2f", res.PKP, res.Tax)
	}
}

func TestCalculatePayrollNoEarnings(t *testing.T) {
	res := CalculatePayroll(PayrollCalcInput{TaxStatus: "TK/0", Settings: defaultTestSettings(), Brackets: defaultTestBrackets()})
	if res.Gross != 0 || res.Net != 0 || res.Tax != 0 {
		t.Errorf("expected zero result, got %+v", res)
	}
}
