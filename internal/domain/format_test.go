package domain_test

import (
	"testing"

	"forecast/internal/domain"
)

func TestSourceFormat(t *testing.T) {
	tests := []struct {
		name        string
		format      domain.SourceFormat
		wantString  string
		wantSupport bool
		wantGRIB    bool
		wantNetCDF  bool
	}{
		{name: "unknown", format: domain.FormatUnknown, wantString: "unknown"},
		{name: "GRIB1", format: domain.FormatGRIB1, wantString: "grib1", wantSupport: true, wantGRIB: true},
		{name: "GRIB2", format: domain.FormatGRIB2, wantString: "grib2", wantSupport: true, wantGRIB: true},
		{name: "NetCDF3", format: domain.FormatNetCDF3, wantString: "netcdf3", wantSupport: true, wantNetCDF: true},
		{name: "NetCDF4", format: domain.FormatNetCDF4, wantString: "netcdf4", wantSupport: true, wantNetCDF: true},
		{name: "unrecognized", format: "grib3", wantString: "grib3"},
		{name: "uppercase", format: "GRIB1", wantString: "GRIB1"},
		{name: "whitespace", format: " grib1 ", wantString: " grib1 "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.format.String(); got != tt.wantString {
				t.Errorf("String() = %q, want %q", got, tt.wantString)
			}
			if got := tt.format.IsSupported(); got != tt.wantSupport {
				t.Errorf("IsSupported() = %t, want %t", got, tt.wantSupport)
			}
			if got := tt.format.IsGRIB(); got != tt.wantGRIB {
				t.Errorf("IsGRIB() = %t, want %t", got, tt.wantGRIB)
			}
			if got := tt.format.IsNetCDF(); got != tt.wantNetCDF {
				t.Errorf("IsNetCDF() = %t, want %t", got, tt.wantNetCDF)
			}
		})
	}
}
