// Package grib streams global instantaneous total cloud cover, one message at a time.
package grib

/*
#cgo pkg-config: eccodes
#include <eccodes.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static FILE* open_grib(const char* path){return fopen(path,"rb");}
static codes_handle* next_grib(FILE* f,int* err){
 return codes_grib_handle_new_from_file(NULL,f,err);
}
typedef struct {
 char name[64],level[64],step[64],grid[64],units[64];
 long date,clock,validDate,validClock,nj,ni,n,scan,global;
 double lon,lat,dx,dy,missing;
 size_t count;
 int selected;
} info;
#define GET(call) do{int rc=(call);if(rc)return rc;}while(0)
#define STR(key,field) do{size_t len=sizeof(m->field);GET(codes_get_string(h,key,m->field,&len));}while(0)
#define LNG(key,field) GET(codes_get_long(h,key,&m->field))
#define DBL(key,field) GET(codes_get_double(h,key,&m->field))
static int metadata(codes_handle* h,info* m){
 STR("shortName",name);
 if(strcmp(m->name,"tcc"))return 0;
 STR("typeOfLevel",level);
 STR("stepType",step);
 if((strcmp(m->level,"surface")&&strcmp(m->level,"atmosphere")&&strcmp(m->level,"entireAtmosphere"))||strcmp(m->step,"instant"))return 0;
 m->selected=1;
 STR("gridType",grid);STR("units",units);
 LNG("dataDate",date);LNG("dataTime",clock);
 LNG("validityDate",validDate);LNG("validityTime",validClock);
 LNG("Nj",nj);LNG("scanningMode",scan);
 DBL("longitudeOfFirstGridPointInDegrees",lon);
 DBL("latitudeOfFirstGridPointInDegrees",lat);
 DBL("missingValue",missing);
 GET(codes_get_size(h,"values",&m->count));
 if(!strcmp(m->grid,"reduced_gg")){
 LNG("N",n);LNG("global",global);
 }else if(!strcmp(m->grid,"regular_ll")){
 LNG("Ni",ni);DBL("iDirectionIncrementInDegrees",dx);DBL("jDirectionIncrementInDegrees",dy);
 }
 return 0;
}
static int rows(codes_handle* h,long n,double* lat,long* widths){
 size_t len=2*n;
 GET(codes_get_gaussian_latitudes(n,lat));
 GET(codes_get_long_array(h,"pl",widths,&len));
 return len==2*n?0:CODES_WRONG_ARRAY_SIZE;
}
static int read_values(codes_handle* h,float* values,size_t count){
 size_t len=count;
 GET(codes_get_float_array(h,"values",values,&len));
 return len==count?0:CODES_WRONG_ARRAY_SIZE;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"
)

var ErrNoCloud = errors.New("no usable instantaneous total cloud cover messages")

type Frame struct {
	Run, Valid time.Time
	Grid       *Grid
}

func check(code C.int) error {
	if code == 0 {
		return nil
	}
	return fmt.Errorf("ecCodes: %s", C.GoString(C.codes_get_error_message(code)))
}
func timestamp(day, clock C.long) (time.Time, error) {
	return time.Parse("200601021504", fmt.Sprintf("%08d%04d", day, clock))
}

func Walk(ctx context.Context, path string, visit func(Frame) error) error {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	f, err := C.open_grib(p)
	if f == nil {
		return fmt.Errorf("open GRIB: %w", err)
	}
	defer C.fclose(f)
	found := false
	for i := 1; ; i++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		var code C.int
		h := C.next_grib(f, &code)
		if h == nil {
			if code != 0 && code != C.CODES_END_OF_FILE {
				return check(code)
			}
			if !found {
				return ErrNoCloud
			}
			return nil
		}
		frame, err := decode(h)
		C.codes_handle_delete(h)
		if err != nil {
			return fmt.Errorf("GRIB message %d: %w", i, err)
		}
		if frame.Grid == nil {
			continue
		}
		found = true
		if err = visit(frame); err != nil {
			return err
		}
	}
}

func decode(h *C.codes_handle) (Frame, error) {
	var m C.info
	if err := check(C.metadata(h, &m)); err != nil {
		return Frame{}, err
	}
	if m.selected == 0 {
		return Frame{}, nil
	}
	run, err := timestamp(m.date, m.clock)
	if err != nil {
		return Frame{}, err
	}
	valid, err := timestamp(m.validDate, m.validClock)
	if err != nil {
		return Frame{}, err
	}
	if valid.Before(run) || m.scan != 0 || m.nj < 2 || m.nj > 65536 || m.count == 0 || m.count > 100000000 {
		return Frame{}, errors.New("unsupported GRIB geometry or time")
	}
	heights := int(m.nj)
	lat := make([]float64, heights)
	widths := make([]C.long, heights)
	switch kind := C.GoString(&m.grid[0]); kind {
	case "reduced_gg":
		if m.n != m.nj/2 || m.nj%2 != 0 || m.global != 1 || m.lon != 0 {
			return Frame{}, errors.New("expected full Gaussian grid starting at 0°")
		}
		if err = check(C.rows(h, m.n, (*C.double)(&lat[0]), &widths[0])); err != nil {
			return Frame{}, err
		}
	case "regular_ll":
		if m.ni < 2 || math.Abs(float64(m.dx)*float64(m.ni)-360) > 1e-4 || m.dy <= 0 || m.lat < 85 || m.lat-m.dy*C.double(heights-1) > -85 {
			return Frame{}, errors.New("expected global regular grid")
		}
		for j := range lat {
			lat[j] = float64(m.lat) - float64(j)*float64(m.dy)
			widths[j] = m.ni
		}
	default:
		return Frame{}, fmt.Errorf("unsupported grid %s", kind)
	}
	var scale float32 = 1
	switch units := C.GoString(&m.units[0]); units {
	case "%":
		scale = 0.01
	case "(0 - 1)", "0-1", "1", "Proportion":
	default:
		return Frame{}, fmt.Errorf("unsupported TCC units %q", units)
	}
	values := make([]float32, int(m.count))
	if err = check(C.read_values(h, (*C.float)(&values[0]), m.count)); err != nil {
		return Frame{}, err
	}
	hasData := false
	for i, v := range values {
		if v == float32(m.missing) || math.IsNaN(float64(v)) {
			values[i] = float32(math.NaN())
			continue
		}
		hasData = true
		values[i] = min(1, max(0, v*scale))
	}
	if !hasData {
		return Frame{}, nil
	}
	g := &Grid{lat: lat, origin: float64(m.lon), rows: make([][]float32, heights)}
	for j, n := range widths {
		if n < 2 || n > C.long(len(values)) {
			return Frame{}, errors.New("invalid GRIB row length")
		}
		g.rows[j] = values[:n]
		values = values[n:]
	}
	if len(values) != 0 {
		return Frame{}, errors.New("incomplete GRIB geometry")
	}
	return Frame{run, valid, g}, nil
}
