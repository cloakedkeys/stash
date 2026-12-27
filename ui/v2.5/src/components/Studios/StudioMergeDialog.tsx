import { Button, Form } from "react-bootstrap";
import React, { useEffect, useMemo, useState } from "react";
import { FormattedMessage, useIntl } from "react-intl";
import { faExchangeAlt, faSignInAlt } from "@fortawesome/free-solid-svg-icons";
import { Icon } from "../Shared/Icon";
import { ModalComponent } from "src/components/Shared/Modal";
import { useStudioMerge } from "src/core/StashService";
import { useToast } from "src/hooks/Toast";
import { PatchComponent } from "src/patch";
import { Studio, StudioSelect } from "./StudioSelect";

interface IStudioMergeModalProps {
  show: boolean;
  onClose: (mergedID?: string) => void;
  studios: Studio[];
}

export const StudioMergeModal: React.FC<IStudioMergeModalProps> =
  PatchComponent("StudioMergeModal", ({ show, onClose, studios }) => {
    const intl = useIntl();
    const Toast = useToast();

    const [src, setSrc] = useState<Studio[]>([]);
    const [dest, setDest] = useState<Studio>();
    const [running, setRunning] = useState(false);
    const [mergeStudios] = useStudioMerge();

    const srcIDs = useMemo(() => src.map((s) => s.id), [src]);
    const destIDs = useMemo(() => (dest ? [dest.id] : []), [dest]);

    useEffect(() => {
      if (studios.length > 0) {
        setDest(studios[0]);
        setSrc(studios.slice(1));
      }
    }, [studios]);

    async function onMerge() {
      if (!dest) return;

      try {
        setRunning(true);
        await mergeStudios({
          variables: { input: { source: srcIDs, destination: dest.id } },
        });
        Toast.success(intl.formatMessage({ id: "toast.merged_studios" }));
        onClose(dest.id);
      } catch (e) {
        Toast.error(e);
      } finally {
        setRunning(false);
      }
    }

    function swap() {
      if (!dest || src.length === 0) return;
      setSrc([...src.slice(1), dest]);
      setDest(src[0]);
    }

    return (
      <ModalComponent
        show={show}
        header={intl.formatMessage({ id: "actions.merge" })}
        icon={faSignInAlt}
        accept={{
          text: intl.formatMessage({ id: "actions.merge" }),
          onClick: onMerge,
        }}
        disabled={!dest || src.length === 0}
        cancel={{ variant: "secondary", onClick: () => onClose() }}
        isRunning={running}
      >
        <Form.Group controlId="source">
          <Form.Label>
            <FormattedMessage id="dialogs.merge.source" />
          </Form.Label>
          <StudioSelect
            isMulti
            creatable={false}
            onSelect={(items) => setSrc(items)}
            values={src}
            excludeIds={destIDs}
            menuPortalTarget={document.body}
          />
        </Form.Group>
        <Form.Group className="text-center">
          <Button
            variant="secondary"
            onClick={swap}
            disabled={!dest || src.length === 0}
            title={intl.formatMessage({ id: "actions.swap" })}
          >
            <Icon className="fa-fw" icon={faExchangeAlt} />
          </Button>
        </Form.Group>
        <Form.Group controlId="destination">
          <Form.Label>
            <FormattedMessage id="dialogs.merge.destination" />
          </Form.Label>
          <StudioSelect
            isMulti={false}
            creatable={false}
            onSelect={(items) => setDest(items[0])}
            values={dest ? [dest] : undefined}
            excludeIds={srcIDs}
            menuPortalTarget={document.body}
          />
        </Form.Group>
        <Form.Text className="text-muted">
          <FormattedMessage id="dialogs.merge.studios_help" />
        </Form.Text>
      </ModalComponent>
    );
  });

export default StudioMergeModal;
