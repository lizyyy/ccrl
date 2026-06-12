package sqlancer;

import static org.junit.jupiter.api.Assertions.assertEquals;

import org.junit.jupiter.api.Test;

import com.beust.jcommander.JCommander;

/**
 * Verify that reducer-related CLI flags (--statement-reducer-max-time, --ast-reducer-max-time,
 * --statement-reducer-max-steps, --ast-reducer-max-steps) set the correct fields and that
 * their help descriptions match the intended reducer.
 */
public class TestReducerOptions {

    private MainOptions parseOptions(String... args) {
        MainOptions options = new MainOptions();
        JCommander.newBuilder().addObject(options).build().parse(args);
        return options;
    }

    @Test
    public void testStatementReducerMaxTime() {
        MainOptions options = parseOptions("--statement-reducer-max-time=120");
        assertEquals(120L, options.getMaxStatementReduceTime(),
                "--statement-reducer-max-time should set the statement reducer time limit");
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceTime(),
                "--statement-reducer-max-time must not affect the AST reducer time limit");
    }

    @Test
    public void testASTReducerMaxTime() {
        MainOptions options = parseOptions("--ast-reducer-max-time=60");
        assertEquals(60L, options.getMaxASTReduceTime(),
                "--ast-reducer-max-time should set the AST reducer time limit");
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceTime(),
                "--ast-reducer-max-time must not affect the statement reducer time limit");
    }

    @Test
    public void testStatementReducerMaxSteps() {
        MainOptions options = parseOptions("--statement-reducer-max-steps=500");
        assertEquals(500L, options.getMaxStatementReduceSteps(),
                "--statement-reducer-max-steps should set the statement reducer step limit");
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceSteps(),
                "--statement-reducer-max-steps must not affect the AST reducer step limit");
    }

    @Test
    public void testASTReducerMaxSteps() {
        MainOptions options = parseOptions("--ast-reducer-max-steps=300");
        assertEquals(300L, options.getMaxASTReduceSteps(),
                "--ast-reducer-max-steps should set the AST reducer step limit");
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceSteps(),
                "--ast-reducer-max-steps must not affect the statement reducer step limit");
    }

    @Test
    public void testAllReducerOptionsIndependent() {
        MainOptions options = parseOptions(
                "--statement-reducer-max-time=10",
                "--statement-reducer-max-steps=20",
                "--ast-reducer-max-time=30",
                "--ast-reducer-max-steps=40");

        assertEquals(10L, options.getMaxStatementReduceTime());
        assertEquals(20L, options.getMaxStatementReduceSteps());
        assertEquals(30L, options.getMaxASTReduceTime());
        assertEquals(40L, options.getMaxASTReduceSteps());
    }

    @Test
    public void testReducerOptionsDefaults() {
        MainOptions options = parseOptions();
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceTime());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceSteps());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceTime());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceSteps());
    }

    @Test
    public void testReducerDescriptionConsistency() {
        // Ensure descriptions match the correct reducer (no cross-contamination).
        MainOptions options = new MainOptions();
        JCommander jc = JCommander.newBuilder().addObject(options).build();
        jc.parse();

        String stmtTimeDesc = jc.getParameters().stream()
                .filter(p -> p.getNames().contains("--statement-reducer-max-time"))
                .findFirst().orElseThrow().getDescription();
        String astTimeDesc = jc.getParameters().stream()
                .filter(p -> p.getNames().contains("--ast-reducer-max-time"))
                .findFirst().orElseThrow().getDescription();

        // --statement-reducer-max-time description should NOT mention "AST"
        org.junit.jupiter.api.Assertions.assertFalse(stmtTimeDesc.contains("AST"),
                "--statement-reducer-max-time description should not reference AST reducer: " + stmtTimeDesc);
        // --ast-reducer-max-time description should NOT mention "statement reducer"
        org.junit.jupiter.api.Assertions.assertFalse(astTimeDesc.contains("statement reducer"),
                "--ast-reducer-max-time description should not reference statement reducer: " + astTimeDesc);
    }
}
