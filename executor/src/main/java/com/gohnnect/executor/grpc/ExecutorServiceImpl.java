package com.gohnnect.executor.grpc;

import com.gohnnect.executor.engine.ActionRegistry;
import com.gohnnect.executor.engine.ScriptEngine;
import com.gohnnect.executor.engine.ScriptLogger;
import com.gohnnect.executor.proto.*;
import com.gohnnect.executor.util.JsonUtil;
import io.grpc.stub.StreamObserver;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import java.io.PrintWriter;
import java.io.StringWriter;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;

public class ExecutorServiceImpl extends JavaExecutorGrpc.JavaExecutorImplBase {
    private static final Logger logger = LoggerFactory.getLogger(ExecutorServiceImpl.class);
    private final ScriptEngine engine = new ScriptEngine();

    @Override
    public void execute(ExecuteRequest request, StreamObserver<ExecuteResponse> responseObserver) {
        String actionType = request.getActionType();
        ScriptLogger scriptLogger = new ScriptLogger(request.getLogLevel());
        ExecuteResponse.Builder responseBuilder = ExecuteResponse.newBuilder();

        try {
            Map<String, Object> config = JsonUtil.fromJsonToMap(request.getActionConfig());
            Map<String, Object> context = JsonUtil.fromJsonToMap(request.getContext());

            ScriptEngine.ScriptResult result = engine.execute(actionType, config, context, scriptLogger);

            if (result.output != null) {
                responseBuilder.setOutput(JsonUtil.toJson(result.output));
            } else {
                responseBuilder.setOutput("");
            }

            if (result.signal != null) {
                responseBuilder.setSignal(result.signal);
            } else {
                responseBuilder.setSignal("");
            }

        } catch (Throwable t) {
            String stacktrace = getStackTrace(t);
            logger.error("Action {} threw: {}", actionType, t.getMessage(), t);
            responseBuilder.setError(t.getClass().getName() + ": " + t.getMessage());
            responseBuilder.setStacktrace(stacktrace);
        }

        responseBuilder.addAllLogs(scriptLogger.getLogs());
        responseObserver.onNext(responseBuilder.build());
        responseObserver.onCompleted();
    }

    @Override
    public void health(HealthRequest request, StreamObserver<HealthResponse> responseObserver) {
        responseObserver.onNext(HealthResponse.newBuilder()
                .setReady(true)
                .setMessage("OK")
                .build());
        responseObserver.onCompleted();
    }

    @Override
    public void listActions(ListActionsRequest request, StreamObserver<ListActionsResponse> responseObserver) {
        List<ActionRegistry.ActionMetadata> allActions = ActionRegistry.getAllActions();
        
        ListActionsResponse.Builder responseBuilder = ListActionsResponse.newBuilder();
        
        for (ActionRegistry.ActionMetadata action : allActions) {
            responseBuilder.addActions(com.gohnnect.executor.proto.ActionMetadata.newBuilder()
                    .setActionType(action.getActionType())
                    .setCategory(action.getCategory())
                    .setDescription(action.getDescription())
                    .setInputSchema(action.getInputSchema())
                    .build());
        }
        
        responseObserver.onNext(responseBuilder.build());
        responseObserver.onCompleted();
    }

    private String getStackTrace(Throwable t) {
        StringWriter sw = new StringWriter();
        PrintWriter pw = new PrintWriter(sw);
        t.printStackTrace(pw);
        return sw.toString();
    }
}