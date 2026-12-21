package main

import "github.com/ch55secake/conflux/internal/telemetry"

// Kept as a variable so synthetic tests can observe stage instrumentation.
var emitStageTelemetry = telemetry.EmitStage
