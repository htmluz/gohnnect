package com.gohnnect.executor.engine;

import bsh.Interpreter;
import com.gohnnect.executor.util.JsonUtil;

import java.io.InputStream;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

public class ScriptEngine {

    private static final Map<String, String> scriptCache = new ConcurrentHashMap<>();

    public static class ScriptResult {
        public Object output;
        public String signal;
    }

    public ScriptResult execute(String actionType, Map<String, Object> actionConfig, Map<String, Object> context, ScriptLogger logger) throws Exception {
        String scriptCode = getScriptCode(actionType);

        Interpreter interpreter = new Interpreter();
        interpreter.set("actionConfig", actionConfig);
        interpreter.set("context", context);
        interpreter.set("logger", logger);
        
        interpreter.eval("String toJson(Object obj) { return com.gohnnect.executor.util.JsonUtil.toJson(obj); }");
        interpreter.eval("Object fromJson(String json) { return com.gohnnect.executor.util.JsonUtil.fromJson(json); }");

        interpreter.eval(scriptCode);

        ScriptResult result = new ScriptResult();
        try {
            result.output = interpreter.get("output");
        } catch (Exception e) {
            // ignore
        }
        try {
            result.signal = (String) interpreter.get("signal");
        } catch (Exception e) {
            // ignore
        }

        return result;
    }

    private String getScriptCode(String actionType) {
        return scriptCache.computeIfAbsent(actionType, type -> {
            String shortName = type;
            int lastDot = type.lastIndexOf('.');
            if (lastDot >= 0) {
                shortName = type.substring(lastDot + 1);
            }
            String resourcePath = "/scripts/" + shortName + ".bsh";
            try (InputStream is = ScriptEngine.class.getResourceAsStream(resourcePath)) {
                if (is == null) {
                    throw new RuntimeException("no script found for action type: " + type);
                }
                StringBuilder sb = new StringBuilder();
                try (InputStreamReader reader = new InputStreamReader(is, StandardCharsets.UTF_8)) {
                    char[] buffer = new char[1024];
                    int len;
                    while ((len = reader.read(buffer)) != -1) {
                        sb.append(buffer, 0, len);
                    }
                }
                return sb.toString();
            } catch (Exception e) {
                if (e instanceof RuntimeException) {
                    throw (RuntimeException) e;
                }
                throw new RuntimeException("failed to load script for action type: " + type, e);
            }
        });
    }
}