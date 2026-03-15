package storage

const (
	ValidationStatusPass = "pass"
	ValidationStatusInfo = "info"
	ValidationStatusFail = "fail"
)

// ValidationCheck describes one validation result line.
type ValidationCheck struct {
	Name   string
	Status string
	Detail string
}

// ValidationReport summarizes backend-specific validation results.
type ValidationReport struct {
	Backend  string
	DataFile string
	Valid    bool
	Checks   []ValidationCheck
}

func ValidateDataFile(dataFile string) ValidationReport {
	return currentBackend().Validate(dataFile)
}

func newValidationReport(backend, dataFile string) ValidationReport {
	return ValidationReport{
		Backend:  backend,
		DataFile: dataFile,
		Valid:    true,
		Checks:   []ValidationCheck{},
	}
}

func (r *ValidationReport) addCheck(name, status, detail string) {
	if status == ValidationStatusFail {
		r.Valid = false
	}

	r.Checks = append(r.Checks, ValidationCheck{
		Name:   name,
		Status: status,
		Detail: detail,
	})
}
