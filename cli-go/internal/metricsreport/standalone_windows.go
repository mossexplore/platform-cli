package metricsreport

func pinStandaloneDirectory(path string) (func(), error) { return pinReportDirectory(path) }
func publishStandaloneReport(temp, path string) error    { return publishReport(temp, path) }
func OpenStandaloneHTML(path string) error               { return Open(path) }
