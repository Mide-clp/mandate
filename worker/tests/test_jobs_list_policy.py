from mandate_worker import jobs


def test_a_bare_list_policy_is_read_as_jobs():
    got = jobs.parse([{"job": "analyst", "models": [{"provider": "google", "model": "gemini-3.5-flash"}]}])
    assert "analyst" in got


def test_a_policy_of_another_shape_is_ignored():
    assert jobs.parse("nonsense") == {}  # type: ignore[arg-type]
