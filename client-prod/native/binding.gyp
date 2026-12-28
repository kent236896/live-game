{
  "variables": { "spout%": "<!(node -p \"process.env.SPOUT_ROOT.replaceAll(String.fromCharCode(92),'/')\")" },
  "targets": [{
    "target_name": "sender",
    "defines": ["SPOUT_BUILD_STATIC", "NOMINMAX", "NAPI_VERSION=8"],
    "include_dirs": ["<(spout)/SPOUTSDK/SpoutDirectX/SpoutDX", "<(spout)/SPOUTSDK/SpoutGL"],
    "sources": [
      "sender.cpp",
      "<(spout)/SPOUTSDK/SpoutDirectX/SpoutDX/SpoutDX.cpp",
      "<(spout)/SPOUTSDK/SpoutGL/SpoutCopy.cpp",
      "<(spout)/SPOUTSDK/SpoutGL/SpoutDirectX.cpp",
      "<(spout)/SPOUTSDK/SpoutGL/SpoutFrameCount.cpp",
      "<(spout)/SPOUTSDK/SpoutGL/SpoutSenderNames.cpp",
      "<(spout)/SPOUTSDK/SpoutGL/SpoutSharedMemory.cpp",
      "<(spout)/SPOUTSDK/SpoutGL/SpoutUtils.cpp"
    ],
    "libraries": ["d3d11.lib","dxgi.lib","winmm.lib","version.lib","opengl32.lib","psapi.lib","comctl32.lib","shell32.lib","advapi32.lib","user32.lib","gdi32.lib","ole32.lib","shlwapi.lib"],
    "win_delay_load_hook": "true",
    "msvs_settings": { "VCCLCompilerTool": { "ExceptionHandling": 1, "AdditionalOptions": ["/std:c++17", "/utf-8"] } }
  }]
}
