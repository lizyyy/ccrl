package org.jsmart.zerocode.core.runner;

import com.google.inject.Injector;
import org.jsmart.zerocode.core.domain.JsonTestCase;
import org.jsmart.zerocode.core.domain.ScenarioSpec;
import org.jsmart.zerocode.core.utils.SmartUtils;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.ExpectedException;
import org.junit.runner.Description;
import org.junit.runner.notification.Failure;
import org.junit.runner.notification.RunNotifier;
import org.junit.runners.model.FrameworkMethod;

import java.lang.reflect.Method;

import static org.hamcrest.CoreMatchers.is;
import static org.hamcrest.MatcherAssert.assertThat;
import static org.mockito.Mockito.any;
import static org.mockito.Mockito.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

public class ZeroCodeUnitRunnerTest {

    ZeroCodeUnitRunner zeroCodeUnitRunner;

    @Rule
    public ExpectedException expectedException = ExpectedException.none();

    public static class TinySmartJUnitRunnerExampleTester {

        @JsonTestCase("/abcd/path")
        @Test
        public void tinyTestCase2() throws Exception {
        }

        @JsonTestCase("/mac-daddy") //<---- This one will be first in the list, alphabetically sorted
        @Test
        public void tinyTestCase1() throws Exception {
        }

        static String message = "none";
        @Test
        public void test1EqualTo1_pass() throws Exception {
            message = "_pass";
            assertThat(1, is(1));
        }

    }

    @Before
    public void initializeRunner() throws Exception {
        zeroCodeUnitRunner = new ZeroCodeUnitRunner(TinySmartJUnitRunnerExampleTester.class);
    }

    @Test
    public void testWillReadTheAnnotationAndRunVia_BlockJunitRunner() throws Exception {
        assertThat(zeroCodeUnitRunner.getSmartTestCaseNames().size(), is(3));
        assertThat(zeroCodeUnitRunner.getSmartTestCaseNames().get(0), is("/mac-daddy"));
    }

    @Test
    public void testWillReadTheAnnotationAnd_Notify() throws Exception {
        zeroCodeUnitRunner.run(new RunNotifier());
        assertThat(zeroCodeUnitRunner.getCurrentTestCase(), is("/abcd/path"));
    }

    @Test
    public void testPureJUnitExecution() throws Exception {
        zeroCodeUnitRunner.run(new RunNotifier());
        assertThat(zeroCodeUnitRunner.passed, is(true));
        assertThat(TinySmartJUnitRunnerExampleTester.message, is("_pass"));
    }

    // ---- State-pollution regression test ----

    public static class TwoScenarioDummyTest {
        @JsonTestCase("good_scenario.json")
        @Test
        public void goodScenarioTest() {}

        @JsonTestCase("bad_scenario.json")
        @Test
        public void badScenarioTest() {}
    }

    @Test
    public void testPassedIsReset_whenScenarioLoadFails_afterPriorTestPassed() throws Exception {
        SmartUtils mockSmartUtils = mock(SmartUtils.class);
        ScenarioSpec mockSpec = mock(ScenarioSpec.class);

        when(mockSmartUtils.scenarioFileToJava(eq("good_scenario.json"), eq(ScenarioSpec.class)))
                .thenReturn(mockSpec);
        when(mockSmartUtils.scenarioFileToJava(eq("bad_scenario.json"), eq(ScenarioSpec.class)))
                .thenThrow(new RuntimeException("File not found: bad_scenario.json"));

        ZeroCodeMultiStepsScenarioRunner mockMultiStepsRunner = mock(ZeroCodeMultiStepsScenarioRunner.class);
        when(mockMultiStepsRunner.runScenario(eq(mockSpec), any(RunNotifier.class), any(Description.class)))
                .thenReturn(true);

        Injector mockInjector = mock(Injector.class);
        when(mockInjector.getInstance(ZeroCodeMultiStepsScenarioRunner.class))
                .thenReturn(mockMultiStepsRunner);

        ZeroCodeUnitRunner runner = new ZeroCodeUnitRunner(TwoScenarioDummyTest.class) {
            @Override
            protected SmartUtils getInjectedSmartUtilsClass() {
                return mockSmartUtils;
            }

            @Override
            public Injector getMainModuleInjector() {
                return mockInjector;
            }
        };

        Method goodMethod = TwoScenarioDummyTest.class.getMethod("goodScenarioTest");
        Method badMethod = TwoScenarioDummyTest.class.getMethod("badScenarioTest");
        RunNotifier notifier = mock(RunNotifier.class);

        runner.runChild(new FrameworkMethod(goodMethod), notifier);
        assertThat("first scenario should pass", runner.passed, is(true));

        runner.runChild(new FrameworkMethod(badMethod), notifier);
        assertThat("passed must be false when scenario load fails", runner.passed, is(false));
        verify(notifier).fireTestFailure(any(Failure.class));
    }

}