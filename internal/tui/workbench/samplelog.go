package workbench

import (
	"math"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
)

// sampleLog is a synthetic 75-second datalog at 20 Hz: idle, a drive away
// through the gears, a full-throttle pull in 3rd from 2200 to 6900 rpm, a
// shift to 4th, and a coast back to idle. Everything is computed; nothing is
// taken from a real log.
func sampleLog() *datalog.Frame {
	const rate, dur = 20.0, 75.0
	n := int(dur*rate) + 1
	names := []struct{ name, unit string }{
		{"Engine speed", "rpm"},
		{"Vehicle speed", "km/h"},
		{"Gear", ""},
		{"Accelerator pedal", "%"},
		{"Throttle angle", "%"},
		{"Boost target", "hPa"},
		{"Boost actual", "hPa"},
		{"Wastegate duty", "%"},
		{"Lambda target", "λ"},
		{"Lambda actual", "λ"},
		{"Ignition timing cyl 1", "°"},
		{"Knock retard cyl 1", "°"},
		{"Intake air temp", "°C"},
		{"Coolant temp", "°C"},
	}
	f := &datalog.Frame{Name: "3rd-gear-pull.csv", Time: make([]float64, n)}
	for _, c := range names {
		f.Channels = append(f.Channels, &datalog.Channel{Name: c.name, Unit: c.unit, Values: make([]float64, n)})
	}
	set := func(ch, i int, v float64) { f.Channels[ch].Values[i] = v }

	// Small deterministic wobble, so the lines look logged rather than drawn.
	noise := func(i int, k float64) float64 {
		x := float64(i)
		return k * (math.Sin(x*1.7) + 0.6*math.Sin(x*0.37+1) + 0.3*math.Sin(x*5.3+2)) / 1.9
	}
	smooth := func(a, b, t float64) float64 {
		t = math.Max(0, math.Min(1, (t-a)/(b-a)))
		return t * t * (3 - 2*t)
	}

	boostAct := 1013.0
	iat := 31.0
	for i := range n {
		t := float64(i) / rate
		f.Time[i] = t
		var rpm, speed, gear, pedal float64
		switch {
		case t < 8: // idle
			rpm, speed, gear, pedal = 820, 0, 0, 0
		case t < 30: // drive away and cruise, shifting up to 3rd
			p := t - 8
			gear = 1 + math.Min(2, math.Floor(p/6))
			inGear := math.Mod(p, 6)
			if gear == 3 {
				inGear = p - 12
			}
			pedal = 22 + 6*math.Sin(p*0.8)
			if gear < 3 {
				rpm = 1300 + 230*inGear
			} else {
				rpm = 1700 + 50*math.Min(inGear, 10)
			}
			speed = []float64{0, 18, 38, 58}[int(gear)] + 3*inGear
			if gear == 3 {
				speed = 38 + 2.2*math.Min(inGear, 10)
			}
		case t < 38.5: // full-throttle pull in 3rd
			p := t - 30
			gear, pedal = 3, 100*smooth(0, 0.4, p)
			rpm = 2200 + 4700*math.Pow(p/8.5, 1.25)
			speed = rpm / 6900 * 128
		case t < 40: // shift to 4th
			gear, pedal = 4, 60
			rpm = 6900 - 2000*smooth(38.5, 39.2, t)
			speed = 128
		default: // coast back down and idle
			p := t - 40
			gear = math.Max(0, 4-math.Floor(p/7))
			pedal = 8 * (1 - smooth(0, 20, p))
			rpm = 820 + 4100*math.Exp(-p/9)
			speed = math.Max(0, 128-4.2*p)
			if speed == 0 {
				gear = 0
			}
		}
		rpm += noise(i, 12)
		throttle := math.Min(100, pedal*0.92+4)

		target := 1013 + 1250*smooth(2600, 3600, rpm)*smooth(50, 95, pedal)
		if rpm > 6000 && pedal > 90 {
			target -= (rpm - 6000) * 0.35 // taper at the top
		}
		// The turbo spools after the target rises, then overshoots a little.
		lag := 0.11
		if target < boostAct {
			lag = 0.25
		}
		boostAct += (target - boostAct) * lag
		over := 0.0
		if t > 31.4 && t < 32.6 {
			over = 85 * math.Sin((t-31.4)/1.2*math.Pi)
		}
		wgdc := 12 + 70*smooth(1013, 2263, target)
		if pedal > 90 && boostAct < target-150 {
			wgdc = 92
		}

		lamT := 1.0 - 0.18*smooth(1400, 2000, target)
		lamA := lamT + noise(i+7, 0.012) + 0.02*smooth(0, 1, (boostAct-target)/200)
		if pedal < 2 && rpm > 1200 {
			lamA, lamT = 1.6, 1.0 // overrun fuel cut reads lean
		}

		timing := 14 + 18*(1-smooth(1100, 2300, boostAct)) + noise(i+3, 0.4)
		knock := 0.0
		if t > 34.6 && t < 35.4 {
			knock = -2.2 * math.Sin((t-34.6)/0.8*math.Pi)
			timing += knock
		}

		iat += (31 + 9*smooth(1100, 2300, boostAct) - iat) * 0.01
		clt := 88 + 4*smooth(30, 45, t) - 2*smooth(45, 75, t)

		set(0, i, math.Round(rpm))
		set(1, i, math.Round(speed*10)/10)
		set(2, i, gear)
		set(3, i, math.Round(pedal*10)/10)
		set(4, i, math.Round(throttle*10)/10)
		set(5, i, math.Round(target))
		set(6, i, math.Round(boostAct+over+noise(i+11, 6)))
		set(7, i, math.Round(wgdc*10)/10)
		set(8, i, math.Round(lamT*1000)/1000)
		set(9, i, math.Round(lamA*1000)/1000)
		set(10, i, math.Round(timing*10)/10)
		set(11, i, math.Round(knock*10)/10)
		set(12, i, math.Round(iat*10)/10)
		set(13, i, math.Round(clt*10)/10)
	}
	return f
}
