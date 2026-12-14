package cli

import (
	"errors"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/mission"
)

func TestTrainingHost(t *testing.T) {
	c := &config{}
	if c.host().Training != nil {
		t.Fatal("no training without the option")
	}
	ms := []mission.Mission{{ID: "a", Title: "A"}}
	WithTraining(Training{
		Car:      func() (string, string, string, error) { return "car.xdf", "car.bin", "car.csv", nil },
		Missions: func() ([]mission.Mission, error) { return ms, nil },
	})(c)
	tr, err := c.host().Training()
	if err != nil || tr.Def != "car.xdf" || tr.ROM != "car.bin" || tr.Log != "car.csv" || len(tr.Missions) != 1 {
		t.Fatalf("%+v %v", tr, err)
	}
	boom := errors.New("boom")
	c.training.Missions = func() ([]mission.Mission, error) { return nil, boom }
	if _, err := c.host().Training(); !errors.Is(err, boom) {
		t.Errorf("missions error = %v", err)
	}
	c.training.Car = func() (string, string, string, error) { return "", "", "", boom }
	if _, err := c.host().Training(); !errors.Is(err, boom) {
		t.Errorf("car error = %v", err)
	}
}
