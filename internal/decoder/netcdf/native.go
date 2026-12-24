package netcdf

/*
#cgo pkg-config: netcdf

#include <stdlib.h>
#include <netcdf.h>
*/
import "C"
import (
	"fmt"
	"strings"
	"sync"
	"unsafe"
)

var nativeMu sync.Mutex

type NativeError struct {
	Operation string
	Code      int
	Message   string
}

func (e *NativeError) Error() string {
	return fmt.Sprintf("netcdf %s failed (code=%d): %s", e.Operation, e.Code, e.Message)
}

func nativeError(operation string, code C.int) *NativeError {
	if code == C.NC_NOERR {
		return nil
	}

	return &NativeError{
		Operation: operation,
		Code:      int(code),
		Message:   C.GoString(C.nc_strerror(code)),
	}
}

func LibraryVersion() string {
	nativeMu.Lock()
	defer nativeMu.Unlock()

	return C.GoString(C.nc_inq_libvers())
}

func nativeOpen(path string) (int, error) {
	if strings.IndexByte(path, 0) >= 0 {
		return 0, fmt.Errorf("netcdf path contains null byte")
	}

	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	nativeMu.Lock()
	defer nativeMu.Unlock()

	var id C.int

	code := C.nc_open(
		cPath,
		C.NC_NOWRITE,
		&id,
	)

	if err := nativeError("nc_open", code); err != nil {
		return 0, err
	}

	return int(id), nil
}

func nativeClose(id int) error {
	nativeMu.Lock()
	defer nativeMu.Unlock()

	code := C.nc_close(C.int(id))

	if err := nativeError("nc_close", code); err != nil {
		return err
	}
	return nil
}

func nativeDimensionCount(id int) (int, error) {
	nativeMu.Lock()
	defer nativeMu.Unlock()

	var count C.int

	code := C.nc_inq_ndims(
		C.int(id),
		&count,
	)

	if err := nativeError("nc_inq_ndims", code); err != nil {
		return 0, err
	}

	return int(count), nil
}

func nativeDimensionLength(id int, name string) (int, error) {
	if strings.IndexByte(name, 0) >= 0 {
		return 0, fmt.Errorf("dimension name contains null byte")
	}

	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	nativeMu.Lock()
	defer nativeMu.Unlock()

	var dimensionID C.int

	code := C.nc_inq_dimid(
		C.int(id),
		cName,
		&dimensionID,
	)

	if err := nativeError("nc_inq_dimid", code); err != nil {
		return 0, err
	}

	var length C.size_t

	code = C.nc_inq_dimlen(
		C.int(id),
		dimensionID,
		&length,
	)

	if err := nativeError("nc_inq_dimlen", code); err != nil {
		return 0, err
	}

	if uint64(length) > uint64(^uint(0)>>1) {
		return 0, fmt.Errorf(
			"dimension %q length exceeds Go int range",
			name,
		)
	}

	return int(length), nil
}

func nativeVariableCount(id int) (int, error) {
	nativeMu.Lock()
	defer nativeMu.Unlock()

	var count C.int

	code := C.nc_inq_nvars(
		C.int(id),
		&count,
	)

	if err := nativeError("nc_inq_nvars", code); err != nil {
		return 0, err
	}

	return int(count), nil
}

func nativeVariableID(id int, name string) (int, error) {
	if strings.IndexByte(name, 0) >= 0 {
		return 0, fmt.Errorf("variable name contains null byte")
	}

	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	nativeMu.Lock()
	defer nativeMu.Unlock()

	var variableID C.int

	code := C.nc_inq_varid(
		C.int(id),
		cName,
		&variableID,
	)

	if err := nativeError("nc_inq_varid", code); err != nil {
		return 0, err
	}

	return int(variableID), nil
}

func nativeVariableByName(id int, name string) (Variable, error) {
	variableID, err := nativeVariableID(id, name)
	if err != nil {
		return Variable{}, fmt.Errorf(
			"resolve variable %q: %w",
			name,
			err,
		)
	}

	return nativeVariableByID(id, variableID)
}

func nativeTextAttributeLocked(
	id C.int,
	varID C.int,
	name string,
) (string, error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	var attributeType C.nc_type
	var length C.size_t

	code := C.nc_inq_att(
		id,
		varID,
		cName,
		&attributeType,
		&length,
	)

	if code == C.NC_ENOTATT {
		return "", nil
	}

	if err := nativeError("nc_inq_att", code); err != nil {
		return "", err
	}

	if attributeType != C.NC_CHAR {
		return "", fmt.Errorf(
			"attribute %q has unsupported type %d",
			name,
			attributeType,
		)
	}

	if length == 0 {
		return "", nil
	}

	const maxAttributeLength = 1024 * 1024

	if uint64(length) > maxAttributeLength {
		return "", fmt.Errorf(
			"attribute %q exceeds maximum length",
			name,
		)
	}

	buffer := make([]byte, int(length))

	code = C.nc_get_att_text(
		id,
		varID,
		cName,
		(*C.char)(unsafe.Pointer(&buffer[0])),
	)

	if err := nativeError("nc_get_att_text", code); err != nil {
		return "", err
	}

	return strings.TrimRight(string(buffer), "\x00"), nil
}

func nativeDimensionByIDLocked(
	id C.int,
	dimensionID C.int,
) (Dimension, error) {
	var name [C.NC_MAX_NAME + 1]C.char
	var length C.size_t

	code := C.nc_inq_dim(
		id,
		dimensionID,
		&name[0],
		&length,
	)

	if err := nativeError("nc_inq_dim", code); err != nil {
		return Dimension{}, err
	}

	if uint64(length) > uint64(^uint(0)>>1) {
		return Dimension{}, fmt.Errorf(
			"dimension length exceeds Go int range",
		)
	}

	return Dimension{
		Name:   C.GoString(&name[0]),
		Length: int(length),
	}, nil
}

func nativeVariableByID(
	datasetID int,
	variableID int,
) (Variable, error) {
	nativeMu.Lock()
	defer nativeMu.Unlock()

	id := C.int(datasetID)
	varID := C.int(variableID)

	var name [C.NC_MAX_NAME + 1]C.char
	var dataType C.nc_type
	var dimensionCount C.int

	code := C.nc_inq_var(
		id,
		varID,
		&name[0],
		&dataType,
		&dimensionCount,
		nil,
		nil,
	)

	if err := nativeError("nc_inq_var", code); err != nil {
		return Variable{}, err
	}

	var typeName [C.NC_MAX_NAME + 1]C.char

	code = C.nc_inq_type(
		id,
		dataType,
		&typeName[0],
		nil,
	)

	if err := nativeError("nc_inq_type", code); err != nil {
		return Variable{}, err
	}

	dimensions := make([]Dimension, 0, int(dimensionCount))

	if dimensionCount > 0 {
		dimensionIDs := make([]C.int, int(dimensionCount))

		code = C.nc_inq_vardimid(
			id,
			varID,
			&dimensionIDs[0],
		)

		if err := nativeError("nc_inq_vardimid", code); err != nil {
			return Variable{}, err
		}

		for _, dimensionID := range dimensionIDs {
			dimension, err := nativeDimensionByIDLocked(
				id,
				dimensionID,
			)
			if err != nil {
				return Variable{}, err
			}

			dimensions = append(dimensions, dimension)
		}
	}

	units, err := nativeTextAttributeLocked(id, varID, "units")
	if err != nil {
		return Variable{}, err
	}

	longName, err := nativeTextAttributeLocked(id, varID, "long_name")
	if err != nil {
		return Variable{}, err
	}

	return Variable{
		ID:         variableID,
		Name:       C.GoString(&name[0]),
		DataType:   C.GoString(&typeName[0]),
		Dimensions: dimensions,
		Units:      units,
		LongName:   longName,
	}, nil
}

func nativeReadCoordinate(
	datasetID int,
	variableID int,
	length int,
) ([]float64, error) {
	if length <= 0 {
		return nil, fmt.Errorf(
			"coordinate length must be positive",
		)
	}

	nativeMu.Lock()
	defer nativeMu.Unlock()

	id := C.int(datasetID)
	varID := C.int(variableID)

	var rank C.int

	code := C.nc_inq_varndims(id, varID, &rank)

	if err := nativeError("nc_inq_varndims", code); err != nil {
		return nil, err
	}

	if rank != 1 {
		return nil, fmt.Errorf(
			"coordinate variable must have one dimension, got %d",
			rank,
		)
	}

	values := make([]float64, length)

	start := C.size_t(0)
	count := C.size_t(length)

	code = C.nc_get_vara_double(
		id,
		varID,
		&start,
		&count,
		(*C.double)(unsafe.Pointer(&values[0])),
	)

	if err := nativeError("nc_get_vara_double", code); err != nil {
		return nil, err
	}

	return values, nil
}

func nativeReadFrame(
	datasetID int,
	variableID int,
	timeIndex int,
	width int,
	height int,
) ([]float32, error) {
	if timeIndex < 0 {
		return nil, fmt.Errorf(
			"negative time index: %d",
			timeIndex,
		)
	}

	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf(
			"invalid frame dimensions: %dx%d",
			width,
			height,
		)
	}

	maxInt := int(^uint(0) >> 1)

	if height > maxInt/width {
		return nil, fmt.Errorf(
			"frame dimensions overflow: %dx%d",
			width,
			height,
		)
	}

	size := width * height

	if size > maxInt/4 {
		return nil, fmt.Errorf(
			"frame buffer size overflow: %d",
			size,
		)
	}

	nativeMu.Lock()
	defer nativeMu.Unlock()

	id := C.int(datasetID)
	varID := C.int(variableID)

	var rank C.int

	code := C.nc_inq_varndims(
		id,
		varID,
		&rank,
	)

	if err := nativeError("nc_inq_varndims", code); err != nil {
		return nil, err
	}

	if rank != 3 {
		return nil, fmt.Errorf(
			"frame variable must have exactly 3 dimensions, got %d",
			rank,
		)
	}

	start := [3]C.size_t{
		C.size_t(timeIndex),
		0,
		0,
	}

	count := [3]C.size_t{
		1,
		C.size_t(height),
		C.size_t(width),
	}

	values := make([]float32, size)

	code = C.nc_get_vara_float(
		id,
		varID,
		&start[0],
		&count[0],
		(*C.float)(unsafe.Pointer(&values[0])),
	)

	if err := nativeError("nc_get_vara_float", code); err != nil {
		return nil, err
	}

	return values, nil
}
