from longtail_worker.secrets import secret_value

NAMES = ("APP_EXAMPLE_KEY", "EXAMPLE_KEY", "APP_EXAMPLE_KEY_FILE", "EXAMPLE_KEY_FILE")


def test_prefixed_then_plain_variables_then_files(tmp_path, monkeypatch):
    for n in NAMES:
        monkeypatch.delenv(n, raising=False)
    assert secret_value("EXAMPLE_KEY", "APP_") is None
    plain, prefixed = tmp_path / "plain", tmp_path / "prefixed"
    plain.write_text("plain-file\n")
    monkeypatch.setenv("EXAMPLE_KEY_FILE", str(plain))
    assert secret_value("EXAMPLE_KEY", "APP_") == "plain-file"
    prefixed.write_text("prefixed-file\n")
    monkeypatch.setenv("APP_EXAMPLE_KEY_FILE", str(prefixed))
    assert secret_value("EXAMPLE_KEY", "APP_") == "prefixed-file"
    monkeypatch.setenv("EXAMPLE_KEY", " plain ")
    assert secret_value("EXAMPLE_KEY", "APP_") == "plain"
    monkeypatch.setenv("APP_EXAMPLE_KEY", "prefixed")
    assert secret_value("EXAMPLE_KEY", "APP_") == "prefixed"
    monkeypatch.setenv("APP_EXAMPLE_KEY", "  ")
    assert secret_value("EXAMPLE_KEY", "APP_") == "plain"
