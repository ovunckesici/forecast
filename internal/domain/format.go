package domain

type SourceFormat string

const (
	FormatUnknown SourceFormat = ""
	FormatGRIB1   SourceFormat = "grib1"
	FormatGRIB2   SourceFormat = "grib2"
	FormatNetCDF3 SourceFormat = "netcdf3"
	FormatNetCDF4 SourceFormat = "netcdf4"
)

func (f SourceFormat) String() string {
	if f == FormatUnknown {
		return "unknown"
	}

	return string(f)
}

func (f SourceFormat) IsSupported() bool {
	switch f {
	case FormatGRIB1, FormatGRIB2, FormatNetCDF3, FormatNetCDF4:
		return true
	default:
		return false
	}
}

func (f SourceFormat) IsGRIB() bool {
	return f == FormatGRIB1 || f == FormatGRIB2
}

func (f SourceFormat) IsNetCDF() bool {
	return f == FormatNetCDF3 || f == FormatNetCDF4
}
