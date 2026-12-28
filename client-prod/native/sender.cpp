// Electron main process, Windows x64. The OSR frame owns the input NT handle.
#include <node_api.h>
#include <windows.h>
#include <d3d11_1.h>
#include <wrl/client.h>
#include <SpoutDX.h>
#include <cstring>
#include <memory>
#include <string>

using Microsoft::WRL::ComPtr;
namespace {
struct Output {
    ComPtr<ID3D11Device1> device;
    ComPtr<ID3D11DeviceContext> context;
    ComPtr<ID3D11Texture2D> bridge;
    DXGI_FORMAT format = DXGI_FORMAT_UNKNOWN;
    spoutDX sender;
    std::string name;

    ~Output() {
        sender.ReleaseSender();
        sender.CloseDirectX11();
    }

    bool open(HANDLE handle, const char* requested, ID3D11Texture2D** source) {
        // Select the adapter by actually opening the borrowed texture.
        ComPtr<IDXGIFactory1> factory;
        if (FAILED(CreateDXGIFactory1(IID_PPV_ARGS(&factory)))) return false;
        for (UINT i = 0; ; ++i) {
            ComPtr<IDXGIAdapter1> adapter;
            if (FAILED(factory->EnumAdapters1(i, &adapter))) return false;
            ComPtr<ID3D11Device> base;
            if (FAILED(D3D11CreateDevice(adapter.Get(), D3D_DRIVER_TYPE_UNKNOWN, nullptr,
                D3D11_CREATE_DEVICE_BGRA_SUPPORT, nullptr, 0, D3D11_SDK_VERSION,
                &base, nullptr, context.ReleaseAndGetAddressOf()))) continue;
            if (FAILED(base.As(&device))) continue;
            if (FAILED(device->OpenSharedResource1(handle, IID_PPV_ARGS(source)))) continue;
            name = requested;
            return sender.OpenDirectX11(base.Get()) && sender.SetSenderName(name.c_str());
        }
    }

    bool send(HANDLE handle, const char* requested) {
        ComPtr<ID3D11Texture2D> input;
        if (!device) {
            if (!open(handle, requested, input.GetAddressOf())) return false;
        } else if (name != requested || FAILED(device->OpenSharedResource1(handle, IID_PPV_ARGS(&input)))) {
            return false;
        }
        D3D11_TEXTURE2D_DESC desc{};
        input->GetDesc(&desc);
        if (desc.Width != 1080 || desc.Height != 1920 || desc.SampleDesc.Count != 1 ||
            desc.MipLevels != 1 || desc.ArraySize != 1 ||
            (desc.Format != DXGI_FORMAT_B8G8R8A8_UNORM && desc.Format != DXGI_FORMAT_R8G8B8A8_UNORM))
            return false;
        if (!bridge || format != desc.Format) {
            desc.MiscFlags = D3D11_RESOURCE_MISC_SHARED;
            desc.Usage = D3D11_USAGE_DEFAULT;
            desc.BindFlags = D3D11_BIND_SHADER_RESOURCE | D3D11_BIND_RENDER_TARGET;
            desc.CPUAccessFlags = 0;
            if (FAILED(device->CreateTexture2D(&desc, nullptr, bridge.ReleaseAndGetAddressOf()))) return false;
            format = desc.Format;
        }
        ComPtr<IDXGIKeyedMutex> lock;
        if (SUCCEEDED(input.As(&lock)) && lock->AcquireSync(0, 0) != S_OK) return false;
        context->CopyResource(bridge.Get(), input.Get());
        context->Flush();
        if (lock && FAILED(lock->ReleaseSync(0))) return false;
        return SUCCEEDED(device->GetDeviceRemovedReason()) && sender.SendTexture(bridge.Get()) &&
               sender.GetName() && name == sender.GetName();
    }
};
std::unique_ptr<Output> output;
void cleanup(void*) { output.reset(); }

napi_value closeOutput(napi_env env, napi_callback_info) {
    cleanup(nullptr);
    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

napi_value sendFrame(napi_env env, napi_callback_info info) {
    napi_value args[2], result;
    size_t count = 2, size = 0, length = 0;
    void* bytes = nullptr;
    char name[128]{};
    bool ok = false;
    if (napi_get_cb_info(env, info, &count, args, nullptr, nullptr) == napi_ok && count == 2 &&
        napi_get_buffer_info(env, args[0], &bytes, &size) == napi_ok && size == sizeof(HANDLE) &&
        napi_get_value_string_utf8(env, args[1], name, sizeof(name), &length) == napi_ok &&
        length > 11 && length < sizeof(name)-1 && std::strncmp(name, "mate_spout_", 11) == 0) {
        HANDLE handle;
        std::memcpy(&handle, bytes, sizeof(handle));
        try {
            if (!output) output = std::make_unique<Output>();
            ok = output->send(handle, name);
        } catch (...) { ok = false; }
        if (!ok) output.reset();
    }
    napi_get_boolean(env, ok, &result);
    return result;
}

napi_value init(napi_env env, napi_value exports) {
    napi_property_descriptor methods[] = {
        {"send", nullptr, sendFrame, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"close", nullptr, closeOutput, nullptr, nullptr, nullptr, napi_default, nullptr}
    };
    napi_add_env_cleanup_hook(env, cleanup, nullptr);
    napi_define_properties(env, exports, 2, methods);
    return exports;
}
}
NAPI_MODULE(NODE_GYP_MODULE_NAME, init)
