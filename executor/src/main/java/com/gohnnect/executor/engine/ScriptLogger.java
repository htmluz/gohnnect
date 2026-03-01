package com.gohnnect.executor.engine;

import com.gohnnect.executor.proto.LogLine;

import java.util.ArrayList;
import java.util.List;

public class ScriptLogger {
    private final List<LogLine> logs = new ArrayList<>();
    private final String effectiveLevel;

    public ScriptLogger(String effectiveLevel) {
        this.effectiveLevel = effectiveLevel != null && !effectiveLevel.isEmpty() ? effectiveLevel.toUpperCase() : "INFO";
    }

    private void log(String level, String message) {
        if (!shouldLog(level)) return;
        synchronized(logs) {
            logs.add(LogLine.newBuilder()
                    .setLevel(level)
                    .setMessage(message == null ? "null" : message)
                    .setTimestampMs(System.currentTimeMillis())
                    .build());
        }
    }

    public void debug(String msg) { log("DEBUG", msg); }
    public void info(String msg) { log("INFO", msg); }
    public void warn(String msg) { log("WARN", msg); }
    public void error(String msg) { log("ERROR", msg); }

    public List<LogLine> getLogs() {
        return new ArrayList<>(logs);
    }

    private boolean shouldLog(String level) {
        int configured = levelToInt(this.effectiveLevel);
        int current = levelToInt(level);
        return current >= configured;
    }

    private int levelToInt(String level) {
        switch (level) {
            case "DEBUG": return 1;
            case "INFO": return 2;
            case "WARN": return 3;
            case "ERROR": return 4;
            default: return 2;
        }
    }
}