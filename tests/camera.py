def wait_for_camera() -> None:
    """PipeWire knows the camera only once its session manager runs."""
    in_session(
        "systemctl --user start wireplumber; timeout 15 sh -c '"
        "until pw-cli ls Node | grep -q Video/Source; do sleep 0.2; done'"
    )
