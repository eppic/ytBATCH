@rem Bridge for the 2.x updater: it runs this file after copying the release zip
@rem over the old install. "exit" ends the old console, so cmd does not go back
@rem into the 2.x scripts that called this file.
@start "" "%~dp0..\ytBATCH.exe" --migrate & exit
