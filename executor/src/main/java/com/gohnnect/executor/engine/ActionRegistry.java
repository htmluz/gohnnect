package com.gohnnect.executor.engine;

import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.ConcurrentHashMap;

public class ActionRegistry {
    
    private static final Map<String, ActionMetadata> actions = new ConcurrentHashMap<>();
    
    static {
        // Register all known Java actions with metadata
        register("br.com.senior.plutaoapp.workflow.actions.CreateStringValueAction", "string", "Creates a string value and stores it in context", "{\"stringValue\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.CreateEmptyListAction", "collection", "Creates an empty list in context", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.CreateEmptyMapAction", "collection", "Creates an empty map in context", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.AddObjectToListAction", "collection", "Adds an object to a list in context", "{\"sourceList\": \"\", \"sourceObjectToAdd\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.AddObjectToMapAction", "collection", "Adds an object to a map in context", "{\"sourceMap\": \"\", \"keyMap\": \"\", \"sourceObjectToAdd\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.DateNowAction", "datetime", "Gets the current date", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.LocalDateNowAction", "datetime", "Gets the current local date", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.DateNowTimestampAction", "datetime", "Gets current timestamp", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertDateToStringAction", "datetime", "Converts date to string", "{\"dateToConvert\": \"\", \"pattern\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertLocalDateToStringAction", "datetime", "Converts local date to string", "{\"dateToConvert\": \"\", \"pattern\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertStringToLocalDate", "datetime", "Converts string to local date", "{\"dateToConvert\": \"\", \"pattern\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertDateToLocalDateAction", "datetime", "Converts date to local date", "{\"targetPath\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertLocalDateToDateAction", "datetime", "Converts local date to date", "{\"targetPath\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertDateStringToNewFormatDateString", "datetime", "Reformats date string", "{\"dateToConvert\": \"\", \"patternFrom\": \"\", \"patternTo\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.SumDayInDateAction", "datetime", "Adds days to a date", "{\"dateToConvert\": \"\", \"days\": 0, \"datePattern\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.DaysBetweenDatesActions", "datetime", "Calculates days between dates", "{\"startDate\": \"\", \"endDate\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.DateOperationsAction", "datetime", "Performs date operations", "{\"targetPath\": \"\", \"operations\": []}");
        register("br.com.senior.plutaoapp.workflow.actions.CreateRandomUUID", "misc", "Generates a random UUID", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.ReturnValueAction", "flow_control", "Returns a value from context", "{\"objectName\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.FinalizeExecutionAction", "flow_control", "Finalizes execution and returns a value", "{\"objectName\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.GoToAction", "flow_control", "Jumps to a specific action", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.IfAction", "flow_control", "Conditional if-else logic", "{\"condition\": \"\", \"alternativeAction\": {}}");
        register("br.com.senior.plutaoapp.workflow.actions.TryCatchAction", "flow_control", "Try-catch block for error handling", "{\"nextAction\": {}, \"alternativeAction\": {}}");
        register("br.com.senior.plutaoapp.workflow.actions.LabelAction", "flow_control", "Label for Goto", "{\"actionName\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ForAction", "flow_control", "Iterates over a list", "{\"listObjectName\": \"\", \"nextAction\": {}, \"alternativeAction\": {}}");
        register("br.com.senior.plutaoapp.workflow.actions.ForMapAction", "flow_control", "Iterates over a map", "{\"mapObjectName\": \"\", \"nextAction\": {}, \"alternativeAction\": {}}");
        register("br.com.senior.plutaoapp.workflow.actions.NextForExecutionObjectAction", "flow_control", "Next iteration in for loop", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.WebServiceRestAction", "http", "Makes a REST HTTP call", "{\"wsUrl\": \"\", \"wsMethod\": \"GET\", \"wsAuthenticationType\": \"\", \"responseType\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.WebServiceSoapAction", "http", "Makes a SOAP HTTP call", "{\"wsUrl\": \"\", \"soapAction\": \"\", \"wsAuthenticationType\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertJsonStringToJsonObjectAction", "data_conversion", "Parses JSON string to object", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertObjectToJsonStringAction", "data_conversion", "Serializes object to JSON string", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertJsonArrayStringToListObjectAction", "data_conversion", "Converts JSON array to list", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertListMapStringObjectToJsonArrayStringAction", "data_conversion", "Converts list to JSON array string", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertObjectToMapStringObjectAction", "data_conversion", "Converts object to map", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertMapStringObjectToJsonStringAction", "data_conversion", "Converts map to JSON string", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertXmlToJsonStringAction", "data_conversion", "Converts XML to JSON", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertXmlStringToObjectAction", "data_conversion", "Converts XML string to object", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertObjectToXmlStringAction", "data_conversion", "Converts object to XML string", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertToByteStreamAction", "data_conversion", "Converts string to bytes", "{\"contentToConvert\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConvertFromByteStreamAction", "data_conversion", "Converts bytes to string", "{\"contentToConvertName\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.CSVToObjectListAction", "data_conversion", "Converts CSV to list of objects", "{\"contentCSVName\": \"\", \"delimiter\": \",\"}");
        register("br.com.senior.plutaoapp.workflow.actions.CSVFromObjectListAction", "data_conversion", "Converts list of objects to CSV", "{\"objectListName\": \"\", \"delimiter\": \",\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ListStringAction", "collection", "Creates a list of strings", "{\"listaString\": []}");
        register("br.com.senior.plutaoapp.workflow.actions.AddStringToListStringAction", "collection", "Adds string to list", "{\"sourceString\": \"\", \"sourceListStr\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.RemoveObjectFromListAction", "collection", "Removes object from list", "{\"sourceList\": \"\", \"sourceObjectToRemove\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.RemoveStringFromMapAction", "collection", "Removes key from map", "{\"sourceList\": \"\", \"mapStringKey\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ReturnObjectByIndexFromListAction", "collection", "Returns object by index from list", "{\"sourceObjectArray\": \"\", \"indexOfObject\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.ReturnObjectByIndexFromArrayAction", "collection", "Returns object by index from array", "{\"sourceObjectArray\": \"\", \"indexOfObject\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.ExtractMapKeysToListStringAction", "collection", "Extracts map keys to list", "{\"sourceObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.FillColumnsNamesAction", "collection", "Fills column names in list", "{\"sourceArrayObject\": \"\", \"sourceListObject\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.StringReplaceAction", "string", "Replaces tokens in string", "{\"stringInput\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.SubstringAction", "string", "Extracts substring", "{\"inputString\": \"\", \"initialIndex\": 0, \"endIndex\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.GenerateHashMD5FromString", "string", "Generates MD5 hash", "{\"inputString\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.IndexOfAction", "string", "Finds index of substring", "{\"inputString\": \"\", \"charactersToFind\": \"\", \"initialIndex\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.RpadAction", "string", "Right pads string", "{\"inputString\": \"\", \"charToAdd\": \"\", \"numberOfChar\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.LpadAction", "string", "Left pads string", "{\"inputString\": \"\", \"charToAdd\": \"\", \"numberOfChar\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.RegexReplaceAction", "string", "Regex replace", "{\"targetPath\": \"\", \"regex\": \"\", \"replacement\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.DecimalStringFormatedStringAction", "string", "Formats decimal string", "{\"decimalValue\": \"\", \"format\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.SplitStringByDelimiterAction", "string", "Splits string by delimiter", "{\"stringInput\": \"\", \"delimiter\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.SplitStringByColumnLenghtAction", "string", "Splits string by column length", "{\"stringInput\": \"\", \"listColumnsSize\": []}");
        register("br.com.senior.plutaoapp.workflow.actions.JoinArrayIntoStringAction", "string", "Joins array into string", "{\"sourceArray\": \"\", \"separatorChar\": \"\", \"prefixChar\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConcatStringFromListStringAction", "string", "Concatenates strings from list", "{\"sourceList\": \"\", \"concatChar\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.SetValueExpressionAction", "expression", "Sets value from expression", "{\"expression\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.SetValueConditionAction", "expression", "Sets value from condition", "{\"condition\": \"\", \"valueTrue\": \"\", \"valueFalse\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.SetStringConditionAction", "expression", "Sets string from condition", "{\"condition\": \"\", \"valueTrue\": \"\", \"valueFalse\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ExecuteJavaAction", "expression", "Executes custom Java code", "{\"code\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ReplaceValueInContextAction", "context", "Replaces value in context", "{\"targetPath\": \"\", \"sourcePath\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ConditionalErrorAction", "flow_control", "Throws error if condition is true", "{\"condition\": \"\", \"errorMessage\": \"\", \"stopExecution\": true}");
        register("br.com.senior.plutaoapp.workflow.actions.ShowErrorMessageInMonitoringAction", "monitoring", "Shows error message in monitoring", "{\"message\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ShowObjectDetailsInMonitoringAction", "monitoring", "Shows object details in monitoring", "{\"objectName\": \"\", \"message\": \"\"}");
        register("br.com.senior.plutaoapp.workflow.actions.ThreadSleepAction", "misc", "Sleeps for specified milliseconds", "{\"sleepTimeInMillis\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.TestConnectionAction", "http", "Tests HTTP connection", "{\"host\": \"\", \"port\": 0}");
        register("br.com.senior.plutaoapp.workflow.actions.ReturnLogIdentifierAction", "misc", "Returns the log identifier", "{}");
        register("br.com.senior.plutaoapp.workflow.actions.CustomStatusReturnAction", "http", "Returns custom HTTP status", "{\"message\": \"\", \"statusCode\": 200}");
        register("br.com.senior.plutaoapp.workflow.actions.ValueValidationAction", "validation", "Validates a value", "{\"targetPath\": \"\", \"validation\": \"\", \"stopExecution\": false}");
        register("br.com.senior.plutaoapp.workflow.actions.CommentAction", "misc", "No-op comment", "{\"actionDescription\": \"\"}");
    }
    
    private static void register(String actionType, String category, String description, String inputSchema) {
        actions.put(actionType, new ActionMetadata(actionType, category, description, inputSchema));
    }
    
    public static List<ActionMetadata> getAllActions() {
        return new ArrayList<>(actions.values());
    }
    
    public static ActionMetadata getAction(String actionType) {
        return actions.get(actionType);
    }
    
    public static class ActionMetadata {
        private final String actionType;
        private final String category;
        private final String description;
        private final String inputSchema;
        
        public ActionMetadata(String actionType, String category, String description, String inputSchema) {
            this.actionType = actionType;
            this.category = category;
            this.description = description;
            this.inputSchema = inputSchema;
        }
        
        public String getActionType() { return actionType; }
        public String getCategory() { return category; }
        public String getDescription() { return description; }
        public String getInputSchema() { return inputSchema; }
    }
}
