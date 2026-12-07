from worker.pipeline import _model_busy


def test_an_overloaded_model_is_told_apart_from_a_service_fault():
    assert _model_busy('google 503: {"message": "This model is currently experiencing high demand."}')
    assert not _model_busy("google 401: API key not valid")
    assert not _model_busy("google 429: quota exceeded for the project")
