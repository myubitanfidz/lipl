package config

import "testing"

func TestValidateAppConfig(t *testing.T) {
    valid := DefaultAppConfig()
    if err := Validate(valid); err != nil {
        t.Fatalf("DefaultAppConfig seharusnya valid, dapat error: %v", err)
    }

    clashHTTPS := DefaultAppConfig()
    clashHTTPS.Ports.HTTPS = 80
    if err := Validate(clashHTTPS); err == nil {
        t.Fatalf("bentrok port HTTP dan HTTPS seharusnya ditolak")
    }

    clashPHPRange := DefaultAppConfig()
    clashPHPRange.Ports.PHPCGIBase = 3304
    clashPHPRange.PHPPoolWorkers = 4 // mencakup 3304, 3305, 3306 (bentrok MySQL)
    if err := Validate(clashPHPRange); err == nil {
        t.Fatalf("bentrok rentang port PHP dengan MySQL seharusnya ditolak")
    }

    tooManyWorkers := DefaultAppConfig()
    tooManyWorkers.PHPPoolWorkers = 32
    if err := Validate(tooManyWorkers); err == nil {
        t.Fatalf("worker PHP melebihi batas maksimal seharusnya ditolak")
    }

    overflowPort := DefaultAppConfig()
    overflowPort.Ports.PHPCGIBase = 65534
    overflowPort.PHPPoolWorkers = 4
    if err := Validate(overflowPort); err == nil {
        t.Fatalf("rentang port PHP melebihi 65535 seharusnya ditolak")
    }
}