import pytest
from typing import List

from mara_pipelines.pipelines import Task
from mara_pipelines.commands.python import RunFunction

class _PythonFuncTestResult:
    has_run = False


def test_run_task():
    """
    A simple test executing a task.
    """
    test_result = _PythonFuncTestResult()

    def python_test_function(result: _PythonFuncTestResult):
        result.has_run = True  # noqa: F841

    assert not test_result.has_run

    task = Task(
        id='run_task',
        description="Unit test test_run_task",
        commands=[RunFunction(function=python_test_function, args=[test_result])])

    assert not test_result.has_run

    task.run()

    assert test_result.has_run


def test_run_task_dynamic_commands():
    """
    A simple test executing a task with callable commands
    """
    import mara_pipelines.ui.node_page

    test_result = _PythonFuncTestResult()

    def python_test_function(result: _PythonFuncTestResult):
        result.has_run = True  # noqa: F841

    def generate_command_list() -> List:
        yield RunFunction(function=lambda t: python_test_function(t), args=[test_result])

    assert not test_result.has_run

    task = Task(
        id='run_task_dynamic_commands',
        description="Unit test test_run_task_dynamic_commands",
        commands=generate_command_list)

    assert not test_result.has_run

    content = mara_pipelines.ui.node_page.node_content(task)
    assert content

    assert not test_result.has_run

    task.run()

    assert test_result.has_run


def test_task_is_dynamic_commands_and_ui_regression():
    """
    Regression test: a plain Task(commands=[...]) must not raise AttributeError
    when accessing is_dynamic_commands or going through the node_page UI path.

    Previously, __dynamic_commands_generator_func was only assigned in the
    callable(commands) branch of Task.__init__, so list-based tasks crashed
    on any access to is_dynamic_commands (including node_content rendering,
    add_command, and add_commands).
    """
    import mara_pipelines.ui.node_page

    def noop():
        pass

    # ---- plain list-based Task ----
    list_task = Task(
        id='list_task',
        description='plain list task',
        commands=[RunFunction(function=noop)])

    assert list_task.is_dynamic_commands is False
    assert len(list_task.commands) == 1

    # UI rendering path must not crash
    content = mara_pipelines.ui.node_page.node_content(list_task)
    assert content

    # add_command / add_commands must work on non-dynamic tasks
    list_task.add_command(RunFunction(function=noop))
    assert len(list_task.commands) == 2

    list_task.add_commands([RunFunction(function=noop)])
    assert len(list_task.commands) == 3

    # ---- Task with empty list ----
    empty_task = Task(id='empty_task', description='no commands', commands=[])
    assert empty_task.is_dynamic_commands is False
    assert empty_task.commands == []
    mara_pipelines.ui.node_page.node_content(empty_task)

    # ---- Task with commands=None ----
    none_task = Task(id='none_task', description='None commands')
    assert none_task.is_dynamic_commands is False
    assert none_task.commands == []

    # ---- dynamic (callable) Task ----
    dyn_task = Task(
        id='dyn_task',
        description='dynamic task',
        commands=lambda: [RunFunction(function=noop)])

    assert dyn_task.is_dynamic_commands is True
    assert len(dyn_task.commands) == 1   # triggers lazy resolution
    assert dyn_task.is_dynamic_commands is True  # still dynamic after resolution

    # dynamic tasks must reject add_command / add_commands
    with pytest.raises(Exception, match='callable commands'):
        dyn_task.add_command(RunFunction(function=noop))

    with pytest.raises(Exception, match='callable commands'):
        dyn_task.add_commands([RunFunction(function=noop)])
