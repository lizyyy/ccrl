package sqlancer;

import static org.junit.jupiter.api.Assertions.assertEquals;

import org.junit.jupiter.api.Test;

import com.beust.jcommander.JCommander;

public class TestMainOptionsReducerFlags {

    private MainOptions parse(String... args) {
        MainOptions options = new MainOptions();
        JCommander.newBuilder().addObject(options).build().parse(args);
        return options;
    }

    @Test
    public void testStatementReducerMaxTimeMapsCorrectly() {
        MainOptions options = parse("--statement-reducer-max-time=120");
        assertEquals(120, options.getMaxStatementReduceTime());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceTime());
    }

    @Test
    public void testASTReducerMaxTimeMapsCorrectly() {
        MainOptions options = parse("--ast-reducer-max-time=300");
        assertEquals(300, options.getMaxASTReduceTime());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceTime());
    }

    @Test
    public void testStatementReducerMaxStepsMapsCorrectly() {
        MainOptions options = parse("--statement-reducer-max-steps=50");
        assertEquals(50, options.getMaxStatementReduceSteps());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceSteps());
    }

    @Test
    public void testASTReducerMaxStepsMapsCorrectly() {
        MainOptions options = parse("--ast-reducer-max-steps=200");
        assertEquals(200, options.getMaxASTReduceSteps());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceSteps());
    }

    @Test
    public void testBothReducerTimeLimitsIndependent() {
        MainOptions options = parse("--statement-reducer-max-time=60", "--ast-reducer-max-time=180");
        assertEquals(60, options.getMaxStatementReduceTime());
        assertEquals(180, options.getMaxASTReduceTime());
    }

    @Test
    public void testBothReducerStepLimitsIndependent() {
        MainOptions options = parse("--statement-reducer-max-steps=10", "--ast-reducer-max-steps=20");
        assertEquals(10, options.getMaxStatementReduceSteps());
        assertEquals(20, options.getMaxASTReduceSteps());
    }

    @Test
    public void testDefaultsAreNoLimit() {
        MainOptions options = parse();
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceTime());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceTime());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxStatementReduceSteps());
        assertEquals(MainOptions.NO_REDUCE_LIMIT, options.getMaxASTReduceSteps());
    }
}
